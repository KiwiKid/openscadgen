package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/kiwikid/openscadgen/pkg"
	"github.com/kiwikid/openscadgen/pkg/models"
	"github.com/kiwikid/openscadgen/pkg/templates"
)

const testRunSummaryFilename = ".openscadgen-test-run.json"

var (
	progressMap         = make(map[string]chan string)
	cancelMap           = make(map[string]chan struct{}) // retained for legacy progress test setup
	resultMap           = make(map[string]models.ProcessResult)
	configMap           = make(map[string]*models.Config)
	instanceResultsMap  = make(map[string][]models.InstanceConfig) // Track individual instance results
	jobErrorMap         = make(map[string]string)
	lastTestRunByConfig = make(map[string]models.TestRunSummary)
	mu                  sync.Mutex
)

func testRunSummary(result models.ProcessResult) models.TestRunSummary {
	summary := models.TestRunSummary{RanAt: time.Now()}
	for _, stlResult := range result.STLResults {
		for _, testResult := range stlResult.Tests {
			if testResult.Passed {
				summary.Passing++
			} else {
				summary.Failing++
			}
		}
	}
	for _, imageResult := range result.ImageResults {
		for _, testResult := range imageResult.Tests {
			if testResult.Passed {
				summary.Passing++
			} else {
				summary.Failing++
			}
		}
	}
	return summary
}

func hasTestResults(result models.ProcessResult) bool {
	for _, stlResult := range result.STLResults {
		if len(stlResult.Tests) > 0 {
			return true
		}
	}
	for _, imageResult := range result.ImageResults {
		if len(imageResult.Tests) > 0 {
			return true
		}
	}
	return false
}

func testRunSummaryPath(config *models.Config) string {
	return filepath.Join(pkg.GetOutputPaths(config).ExportFolderPath, testRunSummaryFilename)
}

func saveTestRunSummary(config *models.Config, summary models.TestRunSummary) error {
	contents, err := json.Marshal(summary)
	if err != nil {
		return fmt.Errorf("encode test run summary: %w", err)
	}
	path := testRunSummaryPath(config)
	if err := os.WriteFile(path+".tmp", contents, 0o644); err != nil {
		return fmt.Errorf("write test run summary: %w", err)
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		return fmt.Errorf("save test run summary: %w", err)
	}
	return nil
}

func latestTestRun(config *models.Config) *models.TestRunSummary {
	mu.Lock()
	summary, ok := lastTestRunByConfig[config.ConfigFile]
	mu.Unlock()
	if !ok {
		contents, err := os.ReadFile(testRunSummaryPath(config))
		if err != nil || json.Unmarshal(contents, &summary) != nil {
			return nil
		}
	}
	return &summary
}

func renderTestRunSummaryOOB(id string, w http.ResponseWriter) {
	mu.Lock()
	result, ok := resultMap[id]
	mu.Unlock()
	if ok {
		summary := testRunSummary(result)
		_ = templates.TestRunSummaryOOB(&summary).Render(context.Background(), w)
	}
}

func cleanupJobState(id string) {
	delete(resultMap, id)
	delete(configMap, id)
	delete(progressMap, id)
	delete(cancelMap, id)
	delete(instanceResultsMap, id)
	delete(jobErrorMap, id)
}

func trimProgressError(msg string) string {
	return strings.TrimSpace(strings.TrimPrefix(msg, "error:"))
}

// HTMLProgressReporter implements ProgressReporter to send HTML updates
type HTMLProgressReporter struct {
	updates           chan<- string
	config            *models.Config
	jobID             string
	instances         []models.InstanceConfig
	allParamNames     []string
	outputPath        string
	configInputPath   string
	instanceIndex     int
	currentInstanceID string // To track which instance is currently being processed
}

func NewHTMLProgressReporter(updates chan<- string, config *models.Config, jobID string, configInputPath string) *HTMLProgressReporter {
	return &HTMLProgressReporter{
		updates:         updates,
		config:          config,
		jobID:           jobID,
		configInputPath: configInputPath,
	}
}

func (h *HTMLProgressReporter) Update(msg string) {
	// Send terminal-style update
	h.updates <- msg
}

func (h *HTMLProgressReporter) Done() {
	h.updates <- "Complete"
}

func (h *HTMLProgressReporter) Error(err error) {
	h.updates <- "error: " + err.Error()
}

func (h *HTMLProgressReporter) Construct(instances []models.InstanceConfig, nonSkippedInstances int) {
	h.instances = instances

	// Keep live OOB cards rooted at the same versioned export directory as the
	// persisted report and generated image files.
	h.outputPath = pkg.GetOutputPaths(h.config).ExportFolderPath

	var instanceCount int
	paramSet := make(map[string]bool)
	for _, instance := range instances {
		for paramName := range instance.Params {
			paramSet[paramName] = true
		}
		if instance.SkippedReason == "" {
			instanceCount++
		}
	}

	h.allParamNames = make([]string, 0, len(paramSet))
	for paramName := range paramSet {
		h.allParamNames = append(h.allParamNames, paramName)
	}

	if instanceCount == 0 {
		if h.config.RegexPattern == "" {
			h.updates <- "No instances queued for processing"
		} else {
			h.updates <- fmt.Sprintf("%s - Did not match any instances", h.config.RegexPattern)
		}
	} else {

		h.updates <- fmt.Sprintf("Processing %d instances", instanceCount)
	}
}

func (h *HTMLProgressReporter) StartInstance(instanceId string, name string, instanceIndex int, instanceCount int) {
	h.currentInstanceID = instanceId
	pkg.LogStagef("progress", "Starting instance: %s", instanceId)

	h.updates <- fmt.Sprintf("Starting instance %s", name)
}

func (h *HTMLProgressReporter) FinishInstance() {
	pkg.LogStagef("progress", "FinishInstance called for instance: %s", h.currentInstanceID)

	// Only process if we have a current instance ID (instance was actually started)
	if h.currentInstanceID == "" {
		pkg.LogWarnWithCritical("progress: No current instance ID, skipping FinishInstance", false)
		return
	}

	// Find the completed instance
	var completedInstance *models.InstanceConfig
	for i := range h.instances {
		if h.instances[i].ID == h.currentInstanceID {
			completedInstance = &h.instances[i]
			pkg.LogInfof("progress: Found matching instance: %s (ID: %s)", completedInstance.AutoName, completedInstance.ID)
			break
		}
	}

	if completedInstance != nil {
		pkg.LogInfof("progress: Found completed instance: %s (ID: %s, UniqueID: %s)", completedInstance.AutoName, completedInstance.ID, completedInstance.UniqueID)

		// Send terminal-style update first
		//	h.updates <- fmt.Sprintf("Instance complete: %s", completedInstance.AutoName)

		// Generate HTML card for this instance using templ component
		var htmlCard strings.Builder
		// templates.InstanceCard(*completedInstance, h.outputPath).Render(context.Background(), &htmlCard)

		reportMeta := pkg.BuildReportMeta(models.BuildReportMetaParams{
			IsServerMode:         true,
			ShowAI:               h.config.ShowAI,
			ConfigFilePath:       h.config.ConfigFile,
			ServerFolder:         h.config.ServerFolder,
			Instances:            h.instances,
			TotalQueuedInstances: h.config.TotalQueuedInstances,
		}, models.Results{
			TimeTake: 0,
		})

		templates.InstanceCardV2(*completedInstance, h.outputPath, "complete", h.allParamNames, reportMeta).Render(context.Background(), &htmlCard)

		// Send HTML update
		htmlUpdate := "html:" + htmlCard.String()
		pkg.LogInfof("progress: Sending HTML update for instance: %s (UniqueID: %s, HTML ID will be: instance-%s)", completedInstance.AutoName, completedInstance.UniqueID, completedInstance.UniqueID)
		h.updates <- htmlUpdate

		// Store the completed instance
		mu.Lock()
		if instanceResultsMap[h.jobID] == nil {
			instanceResultsMap[h.jobID] = make([]models.InstanceConfig, 0)
		}
		instanceResultsMap[h.jobID] = append(instanceResultsMap[h.jobID], *completedInstance)
		mu.Unlock()

		h.instanceIndex++

		// Add a small delay to make updates visible
		time.Sleep(500 * time.Millisecond)

		// Clear the current instance ID to prevent reuse
		h.currentInstanceID = ""
	} else {
		pkg.LogWarnWithCritical(fmt.Sprintf("progress: Could not find completed instance for ID: %s", h.currentInstanceID), false)
		// Clear the current instance ID even if not found
		h.currentInstanceID = ""
	}
}

// StartHandler handles starting a new processing job
func StartHandler(w http.ResponseWriter, r *http.Request) {
	id := uuid.New().String()
	updates := make(chan string, 256)
	mu.Lock()
	progressMap[id] = updates
	mu.Unlock()

	var flags models.CmdFlags
	err := json.NewDecoder(r.Body).Decode(&flags)
	if err != nil {
		http.Error(w, "Invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}

	config, _, err := pkg.LoadConfigFromFile(flags)
	if err != nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusBadRequest)
		templates.Warning(fmt.Sprintf("Error loading config:\n%s", err)).Render(r.Context(), w)
		return
	}

	// Store config for later use
	mu.Lock()
	configMap[id] = config
	mu.Unlock()

	updates <- "Queued for rendering"
	if err := enqueueProcessingJob(id, config, flags.ServerModeConfigFile, updates); err != nil {
		mu.Lock()
		jobErrorMap[id] = err.Error()
		mu.Unlock()
		close(updates)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		templates.Warning(err.Error()).Render(r.Context(), w)
		return
	}
	// Return the ID to the client, which will poll /progress?id=...
	w.Write([]byte(id))
}

// ProgressHandler handles progress updates for a job
func ProgressHandler(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	mu.Lock()
	updates, ok := progressMap[id]
	mu.Unlock()
	if !ok {
		success := templates.Success("Progress completed")
		success.Render(context.Background(), w)
		return
	}
	select {
	case msg, ok := <-updates:
		if !ok {
			mu.Lock()
			jobErr, hasErr := jobErrorMap[id]
			cleanupJobState(id)
			mu.Unlock()
			if hasErr {
				w.Header().Set("Content-Type", "text/html")
				w.Header().Set("X-Progress-Status", "error")
				templates.ProgressFailure(jobErr).Render(context.Background(), w)
				return
			}

			// Processing is done, just return "done"
			w.Header().Set("X-Progress-Status", "done")
			done := templates.AllComplete()
			done.Render(context.Background(), w)
			return
		}

		// Check if this is an instance start HTML update
		if strings.HasPrefix(msg, "instance-start-html:") {
			// Render instance start template directly
			htmlContent := strings.TrimPrefix(msg, "instance-start-html:")
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("X-Progress-Status", "progress")
			w.Write([]byte(htmlContent))
			return
		}
		// Check if this is an HTML update
		if strings.HasPrefix(msg, "html:") {
			// For HTML updates (instance completions), return HTMX OOB update
			htmlContent := strings.TrimPrefix(msg, "html:")

			// Drain all available HTML updates from the channel
			// This ensures we don't miss any instance updates
			htmlUpdates := []string{htmlContent}
			var progressMsg string
			draining := true
			for draining {
				select {
				case progressUpdate := <-updates:
					if strings.HasPrefix(progressUpdate, "html:") {
						// Another HTML update, add it to the list
						htmlUpdates = append(htmlUpdates, strings.TrimPrefix(progressUpdate, "html:"))
					} else {
						// Non-HTML update, use it as progress message and stop draining
						progressMsg = progressUpdate
						draining = false
					}
				default:
					// No more updates available, stop draining
					draining = false
					if progressMsg == "" {
						progressMsg = "Instance completed"
					}
				}
			}

			// Combine all HTML updates with proper spacing
			htmlContent = strings.Join(htmlUpdates, "")
			log.Printf("ProgressHandler: Batching %d HTML updates for OOB swap", len(htmlUpdates))

			// Check if processing is complete by checking if we have a result
			mu.Lock()
			_, hasResult := resultMap[id]
			jobErr, hasErr := jobErrorMap[id]
			mu.Unlock()

			if strings.HasPrefix(progressMsg, "error:") || hasErr {
				errMsg := trimProgressError(progressMsg)
				if errMsg == "" {
					errMsg = jobErr
				}
				renderTestRunSummaryOOB(id, w)
				mu.Lock()
				cleanupJobState(id)
				mu.Unlock()
				w.Header().Set("Content-Type", "text/html")
				w.Header().Set("X-Progress-Status", "error")
				templates.ProgressFailure(errMsg).Render(context.Background(), w)
				w.Write([]byte(htmlContent))
			} else if hasResult {
				log.Printf("ProgressHandler: Returning progress complete with %d instance OOB update(s)", len(htmlUpdates))
				// The final instance completion can arrive after Process has stored its
				// result. Keep its OOB card in this terminal response; otherwise the
				// card (and any render error it contains) is silently discarded.
				progressComplete := templates.ProgressComplete()
				w.Header().Set("Content-Type", "text/html")
				w.Header().Set("X-Progress-Status", "complete")
				progressComplete.Render(context.Background(), w)
				renderTestRunSummaryOOB(id, w)
				w.Write([]byte(htmlContent))
			} else {
				log.Printf("ProgressHandler: Returning progress update for instance: %s", progressMsg)
				// Return progress update and instance HTML as OOB updates
				progressUpdate := templates.ProgressUpdate(progressMsg, id, true)
				w.Header().Set("Content-Type", "text/html")
				w.Header().Set("X-Progress-Status", "html")
				progressUpdate.Render(context.Background(), w)
				w.Write([]byte(htmlContent))
			}
		} else if msg == "Complete" {
			// "Complete" message signals processing is done
			// Check if we have a result to confirm completion
			mu.Lock()
			_, hasResult := resultMap[id]
			mu.Unlock()

			if hasResult {
				// Processing is complete
				progressComplete := templates.ProgressComplete()
				w.Header().Set("Content-Type", "text/html")
				w.Header().Set("X-Progress-Status", "complete")
				progressComplete.Render(context.Background(), w)
				renderTestRunSummaryOOB(id, w)
			} else {
				// Still processing, show the message and keep polling
				progressUpdate := templates.ProgressUpdate(msg, id, true)
				w.Header().Set("Content-Type", "text/html")
				w.Header().Set("X-Progress-Status", "progress")
				progressUpdate.Render(context.Background(), w)
			}
		} else if strings.HasPrefix(msg, "error:") {
			renderTestRunSummaryOOB(id, w)
			mu.Lock()
			cleanupJobState(id)
			mu.Unlock()
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("X-Progress-Status", "error")
			templates.ProgressFailure(trimProgressError(msg)).Render(context.Background(), w)
		} else {
			// Return HTMX-compatible progress update with hx-get for next poll
			progressUpdate := templates.ProgressUpdate(msg, id, true)
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("X-Progress-Status", "progress")
			progressUpdate.Render(context.Background(), w)
		}
		/*default:
		// No update available yet, return current state to keep polling
		progressUpdate := templates.ProgressUpdate("Processing...", id, true)
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("X-Progress-Status", "waiting")
		progressUpdate.Render(context.Background(), w)*/
	}
	/*case <-time.After(120 * time.Second):
		// Return HTMX-compatible waiting update with hx-get for next poll
		waitingHTML := fmt.Sprintf(`<div id="progress" hx-get="/progress?id=%s" hx-trigger="every 1s" hx-swap="outerHTML" class="notification is-warning">waiting</div>`, id)
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("X-Progress-Status", fmt.Sprintf("(hmm, its been over 2 minutes, still waiting for %s..)", msg))
		w.Write([]byte(waitingHTML))
	}*/
}

// CancelHandler handles cancellation of a job
func CancelHandler(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if !renderJobQueue.cancel(id) {
		http.NotFound(w, r)
		return
	}
	w.Write([]byte("cancellation requested"))
}

// StartProcessingJob starts a new processing job and returns the job ID
func StartProcessingJob(config *models.Config) string {
	id, err := StartProcessingJobWithError(config)
	if err != nil {
		log.Printf("queue processing job: %v", err)
	}
	return id
}

// StartProcessingJobWithError enqueues work and returns before rendering
// starts. Polling /progress remains the sole client update mechanism.
func StartProcessingJobWithError(config *models.Config) (string, error) {
	id := uuid.New().String()
	updates := make(chan string, 256)
	mu.Lock()
	progressMap[id] = updates
	configMap[id] = config
	mu.Unlock()
	updates <- "Queued for rendering"
	if err := enqueueProcessingJob(id, config, config.ServerModeConfigFile, updates); err != nil {
		mu.Lock()
		cleanupJobState(id)
		mu.Unlock()
		return "", err
	}
	return id, nil
}

func enqueueProcessingJob(id string, config *models.Config, configInputPath string, updates chan string) error {
	return renderJobQueue.submit(id, func(ctx context.Context) {
		progressReporter := NewHTMLProgressReporter(updates, config, id, configInputPath)
		// Server mode normally renders the report on demand and never writes it
		// to disk. The experimental single-file option asks for a portable
		// report.html, so let the normal report stage produce one.
		result, err := pkg.Process(config, progressReporter, ctx.Done(), pkg.Operations{GenerateReport: config.SingleFileReport}, true)
		mu.Lock()
		if hasTestResults(result) {
			summary := testRunSummary(result)
			lastTestRunByConfig[config.ConfigFile] = summary
			if saveErr := saveTestRunSummary(config, summary); saveErr != nil {
				pkg.LogWarnf("Could not save test run summary: %v", saveErr)
			}
			// Keep partial results until the error response is rendered, so the
			// client still receives the failed-test counts.
			resultMap[id] = result
		}
		if err != nil {
			jobErrorMap[id] = err.Error()
		} else {
			resultMap[id] = result
		}
		mu.Unlock()
		if err != nil {
			updates <- "error: " + err.Error()
		}
		close(updates)
	})
}

// GetProgressHTML returns HTML for progress tracking
func GetProgressHTML(id string) string {
	return fmt.Sprintf(`
		<div id="progress" class="notification is-info" hx-get="/progress?id=%s" hx-trigger="every 1s" hx-swap="outerHTML"></div>[[GetProgressHTML]]

		<button class="button is-danger" onclick="fetch('/cancel?id=%s')">Cancel</button>
		<script>
		function poll() {
			fetch('/progress?id=%s').then(r => {
				const status = r.headers.get('X-Progress-Status');
				return r.text().then(msg => ({ status, msg }));
			}).then(({ status, msg }) => {
				if(status === 'complete') {
					// Complete report received, replace the entire page content
					document.documentElement.innerHTML = msg;
				} else if(status === 'html') {
					// HTML update received, append to instances grid
					const grid = document.querySelector('#instances-grid');
					grid.insertAdjacentHTML('beforeend', msg);
					// Continue polling
					setTimeout(poll, 1000);
				} else {
					document.getElementById('progress').innerText = msg;
					if(status !== 'done' && status !== 'cancelled' && !msg.startsWith('error:')) {
						setTimeout(poll, 1000);
					}
				}
			}).catch(err => {
				console.error('Progress polling error:', err);
				setTimeout(poll, 1000);
			});
		}
		poll();
		</script>
	`, id, id, id)
}
