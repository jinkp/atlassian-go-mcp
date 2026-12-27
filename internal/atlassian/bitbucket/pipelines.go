package bitbucket

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/client"
)

// PipelineStep is a step of a pipeline.
type PipelineStep struct {
	UUID              string        `json:"uuid"`
	Name              string        `json:"name,omitempty"`
	State             PipelineState `json:"state"`
	StartedOn         string        `json:"started_on,omitempty"`
	CompletedOn       string        `json:"completed_on,omitempty"`
	DurationInSeconds *int          `json:"duration_in_seconds,omitempty"`
}

// StepLog is the log of a step, or one end of it.
type StepLog struct {
	Text       string
	Cut        bool  // Text is not all of the log
	TotalBytes int64 // of the whole log; -1 if Bitbucket does not say it
}

var uuidForm = regexp.MustCompile(`^\{?([0-9a-fA-F]{8}(?:-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12})\}?$`)

// uuidSegment is a UUID as a segment of a path: in braces, and escaped.
func uuidSegment(what, id string) (string, error) {
	m := uuidForm.FindStringSubmatch(strings.TrimSpace(id))
	if m == nil {
		return "", fmt.Errorf("bitbucket: %q is not the UUID of a %s", client.ErrorText(id), what)
	}
	return url.PathEscape("{" + m[1] + "}"), nil
}

func stepsPath(workspace, repo, pipeline string) (string, error) {
	id, err := uuidSegment("pipeline", pipeline)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("/repositories/%s/%s/pipelines/%s/steps", url.PathEscape(workspace), url.PathEscape(repo), id), nil
}

// ListPipelineSteps lists the steps of a pipeline, by its UUID.
func (s *BitbucketCloudService) ListPipelineSteps(ctx context.Context, workspace, repo, pipeline string) ([]PipelineStep, error) {
	path, err := stepsPath(workspace, repo, pipeline)
	if err != nil {
		return nil, err
	}
	return paginate[PipelineStep](ctx, s, path)
}

// GetPipelineStepLog returns at most maxBytes of the log of a step, in whole
// lines: the end of it, or the start.
func (s *BitbucketCloudService) GetPipelineStepLog(ctx context.Context, workspace, repo, pipeline, step string, maxBytes int, start bool) (*StepLog, error) {
	path, err := stepsPath(workspace, repo, pipeline)
	if err != nil {
		return nil, err
	}
	id, err := uuidSegment("step", step)
	if err != nil {
		return nil, err
	}
	path += "/" + id + "/log"
	ctx = client.AllowReadRedirect(ctx) // documented: 307 to the storage once the step ends
	part := fmt.Sprintf("bytes=-%d", maxBytes)
	if start {
		part = fmt.Sprintf("bytes=0-%d", maxBytes-1)
	}
	resp, err := s.getLog(ctx, path, part)
	if err == nil && resp.StatusCode == http.StatusRequestedRangeNotSatisfiable { // an empty log
		resp.Body.Close()
		resp, err = s.getLog(ctx, path, "")
	}
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if err := statusError(resp); err != nil {
		return nil, err
	}

	total := resp.ContentLength
	if resp.StatusCode == http.StatusPartialContent {
		total = -1
		if _, size, ok := strings.Cut(resp.Header.Get("Content-Range"), "/"); ok {
			if n, err := strconv.ParseInt(size, 10, 64); err == nil {
				total = n
			}
		}
	}
	var kept []byte
	var read int64
	if start {
		kept, err = io.ReadAll(io.LimitReader(resp.Body, int64(maxBytes)+1))
		read = int64(len(kept))
		kept = kept[:min(len(kept), maxBytes)]
	} else {
		end := &tail{max: maxBytes}
		read, err = io.Copy(end, resp.Body) // all of it, if the storage has no ranges
		kept = end.bytes()
		if resp.StatusCode == http.StatusOK {
			total = read
		}
	}
	if err != nil {
		return nil, fmt.Errorf("bitbucket: reading the log: %w", err)
	}
	log := &StepLog{TotalBytes: total, Cut: read > int64(len(kept)) || total > int64(len(kept)) || total < 0 && len(kept) == maxBytes}
	if log.Cut {
		// the first line is a part of one; it stays when there is nothing after it
		if i := bytes.IndexByte(kept, '\n'); !start && len(bytes.TrimSpace(kept[i+1:])) > 0 {
			kept = kept[i+1:]
		}
		if i := bytes.LastIndexByte(kept, '\n'); start && i >= 0 {
			kept = kept[:i+1]
		}
	}
	log.Text = colors.ReplaceAllString(strings.ToValidUTF8(string(kept), ""), "")
	return log, nil
}

// colors are the escape sequences of a terminal.
var colors = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]")

func (s *BitbucketCloudService) getLog(ctx context.Context, path, part string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.resolveURL(path), nil)
	if err != nil {
		return nil, fmt.Errorf("bitbucket: building request: %w", err)
	}
	if part != "" {
		req.Header.Set("Range", part)
	}
	resp, err := s.doer.Do(req)
	if err != nil {
		return nil, fmt.Errorf("bitbucket: request failed: %w", err)
	}
	return resp, nil
}

// tail keeps the last max bytes that are written to it.
type tail struct {
	max int
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if len(t.buf) > 2*t.max+64<<10 {
		t.buf = append(t.buf[:0], t.bytes()...)
	}
	return len(p), nil
}

func (t *tail) bytes() []byte { return t.buf[max(0, len(t.buf)-t.max):] }
