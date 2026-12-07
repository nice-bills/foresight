package predict

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// NodeHeight asks a node for its latest block height. It is a readiness check
// before a run, and the height is recorded with every prediction so the report
// can say what state the predictions were made against.
func NodeHeight(ctx context.Context, remote string) (int64, error) {
	url := remote
	if !strings.Contains(url, "://") {
		url = "http://" + url
	}
	url = strings.TrimRight(url, "/") + "/status"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}
	hc := &http.Client{Timeout: 10 * time.Second}
	resp, err := hc.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return 0, err
	}
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("%s: %s", url, resp.Status)
	}
	var st struct {
		Result struct {
			SyncInfo struct {
				LatestBlockHeight json.RawMessage `json:"latest_block_height"`
			} `json:"sync_info"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &st); err != nil {
		return 0, fmt.Errorf("%s: %w", url, err)
	}
	raw := strings.TrimSpace(string(st.Result.SyncInfo.LatestBlockHeight))
	if raw == "" || raw == "null" {
		return 0, fmt.Errorf("%s: no latest_block_height", url)
	}
	if raw[0] == '"' {
		return strconv.ParseInt(strings.Trim(raw, `"`), 10, 64)
	}
	return strconv.ParseInt(raw, 10, 64)
}
