package usecase

import (
"bytes"
"context"
"fmt"
"io"
"log/slog"
"math"
"math/rand/v2"
"net/http"
"strconv"
"sync"
"time"

"github.com/fikriandarlan/webhook-engine/internal/domain"
"github.com/fikriandarlan/webhook-engine/pkg/signer"
)

const maxResponseBodyLogBytes = 2048 // Simpan maksimal 2KB body respons untuk audit

type DispatcherUsecase struct {
deliveryRepo domain.DeliveryRepository
httpClient   *http.Client
concurrency  int
pollInterval time.Duration
logger       *slog.Logger
}

func NewDispatcherUsecase(
deliveryRepo domain.DeliveryRepository,
httpTimeout time.Duration,
concurrency int,
pollInterval time.Duration,
logger *slog.Logger,
) *DispatcherUsecase {
return &DispatcherUsecase{
deliveryRepo: deliveryRepo,
httpClient: &http.Client{
Timeout: httpTimeout,
},
concurrency:  concurrency,
pollInterval: pollInterval,
logger:       logger,
}
}

// Start menjalankan poller dan worker pool hingga context dibatalkan (Graceful Shutdown)
func (d *DispatcherUsecase) Start(ctx context.Context) {
jobsCh := make(chan domain.DeliveryJob, d.concurrency*2)
var wg sync.WaitGroup

// 1. Nyalakan N worker goroutines
for i := 1; i <= d.concurrency; i++ {
wg.Add(1)
go func(workerID int) {
defer wg.Done()
d.workerLoop(workerID, jobsCh)
}(i)
}

d.logger.Info("webhook dispatcher started",
"concurrency", d.concurrency,
"poll_interval", d.pollInterval.String(),
)

ticker := time.NewTicker(d.pollInterval)
defer ticker.Stop()

// Jalankan polling pertama kali tanpa menunggu tick pertama
d.pollAndDispatch(ctx, jobsCh)

for {
select {
case <-ctx.Done():
d.logger.Info("shutdown signal received, draining active workers...")
close(jobsCh)
wg.Wait()
d.logger.Info("all webhook workers stopped cleanly")
return
case <-ticker.C:
d.pollAndDispatch(ctx, jobsCh)
}
}
}

func (d *DispatcherUsecase) pollAndDispatch(ctx context.Context, jobsCh chan<- domain.DeliveryJob) {
// Gunakan context terpisah berbatas waktu untuk query database agar tidak terputus mendadak
queryCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
defer cancel()

batchSize := d.concurrency * 2
jobs, err := d.deliveryRepo.FetchAndLockPending(queryCtx, batchSize)
if err != nil {
d.logger.Error("failed to poll pending deliveries", "error", err)
return
}

if len(jobs) > 0 {
d.logger.Info("dispatched delivery batch", "count", len(jobs))
}

for _, job := range jobs {
select {
case <-ctx.Done():
return
case jobsCh <- job:
}
}
}

func (d *DispatcherUsecase) workerLoop(workerID int, jobsCh <-chan domain.DeliveryJob) {
for job := range jobsCh {
d.processJob(workerID, job)
}
}

func (d *DispatcherUsecase) processJob(workerID int, job domain.DeliveryJob) {
attemptNum := job.Delivery.AttemptCount + 1
timestamp := strconv.FormatInt(time.Now().Unix(), 10)
signature := signer.Sign(job.Endpoint.SecretKey, timestamp, job.Event.Payload)

// Gunakan context background berbatas waktu agar pengiriman yang sudah diambil tetap tuntas saat shutdown
reqCtx, cancel := context.WithTimeout(context.Background(), d.httpClient.Timeout)
defer cancel()

req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, job.Endpoint.URL, bytes.NewReader(job.Event.Payload))
if err != nil {
d.handleFailure(workerID, job, attemptNum, 0, nil, 0, fmt.Sprintf("build request error: %v", err))
return
}

req.Header.Set("Content-Type", "application/json")
req.Header.Set("User-Agent", "Fikside-Webhook-Engine/1.0")
req.Header.Set("X-Webhook-ID", job.Delivery.ID.String())
req.Header.Set("X-Webhook-Event", job.Event.EventType)
req.Header.Set("X-Webhook-Timestamp", timestamp)
req.Header.Set("X-Webhook-Signature", signature)

start := time.Now()
resp, err := d.httpClient.Do(req)
durationMs := int(time.Since(start).Milliseconds())

if err != nil {
d.handleFailure(workerID, job, attemptNum, durationMs, nil, 0, fmt.Sprintf("http request error: %v", err))
return
}
defer resp.Body.Close()

// Baca maksimal 2KB dari body respons untuk disimpan di tabel audit
bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodyLogBytes))
bodyStr := string(bodyBytes)

// Status 2xx dianggap berhasil
if resp.StatusCode >= 200 && resp.StatusCode < 300 {
attempt := domain.DeliveryAttempt{
AttemptNumber:  attemptNum,
HTTPStatusCode: &resp.StatusCode,
ResponseBody:   &bodyStr,
DurationMs:     durationMs,
}

dbCtx, dbCancel := context.WithTimeout(context.Background(), 5*time.Second)
defer dbCancel()

if updateErr := d.deliveryRepo.MarkDelivered(dbCtx, job.Delivery.ID, attempt); updateErr != nil {
d.logger.Error("failed to mark delivery as delivered",
"worker_id", workerID,
"delivery_id", job.Delivery.ID,
"error", updateErr,
)
return
}

d.logger.Info("webhook delivered successfully",
"worker_id", workerID,
"delivery_id", job.Delivery.ID,
"status_code", resp.StatusCode,
"duration_ms", durationMs,
)
return
}

// Status non-2xx (4xx / 5xx) dianggap gagal dan dijadwalkan retry / DLQ
errMsg := fmt.Sprintf("unexpected HTTP status %d", resp.StatusCode)
d.handleFailure(workerID, job, attemptNum, durationMs, &bodyStr, resp.StatusCode, errMsg)
}

func (d *DispatcherUsecase) handleFailure(
workerID int,
job domain.DeliveryJob,
attemptNum int,
durationMs int,
respBody *string,
statusCode int,
errMsg string,
) {
var statusPtr *int
if statusCode > 0 {
statusPtr = &statusCode
}

attempt := domain.DeliveryAttempt{
AttemptNumber:  attemptNum,
HTTPStatusCode: statusPtr,
ResponseBody:   respBody,
DurationMs:     durationMs,
ErrorMessage:   &errMsg,
}

nextStatus := domain.StatusFailed
var nextRetryAt time.Time

if attemptNum >= job.Delivery.MaxAttempts {
nextStatus = domain.StatusDeadLetter
nextRetryAt = time.Now()
} else {
backoff := calculateExponentialBackoff(attemptNum)
nextRetryAt = time.Now().Add(backoff)
}

dbCtx, dbCancel := context.WithTimeout(context.Background(), 5*time.Second)
defer dbCancel()

if err := d.deliveryRepo.ScheduleRetryOrDLQ(dbCtx, job.Delivery.ID, nextStatus, nextRetryAt, errMsg, attempt); err != nil {
d.logger.Error("failed to schedule retry or DLQ",
"worker_id", workerID,
"delivery_id", job.Delivery.ID,
"error", err,
)
return
}

d.logger.Warn("webhook delivery failed",
"worker_id", workerID,
"delivery_id", job.Delivery.ID,
"attempt", attemptNum,
"max_attempts", job.Delivery.MaxAttempts,
"next_status", nextStatus,
"next_retry_at", nextRetryAt.Format(time.RFC3339),
"error", errMsg,
)
}

// calculateExponentialBackoff menghitung jeda waktu: (2^attempt * 5 detik) + random jitter (0-5 detik)
func calculateExponentialBackoff(attempt int) time.Duration {
baseSeconds := math.Pow(2, float64(attempt)) * 5
jitterSeconds := rand.Float64() * 5.0
total := time.Duration((baseSeconds + jitterSeconds) * float64(time.Second))
return total
}
