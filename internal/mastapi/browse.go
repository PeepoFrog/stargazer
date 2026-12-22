package mastapi

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/PeepFrog/datastsciparser/rgb_configs"
)

func SearchImagesCatalog(
	client *http.Client,
	cfg rgb_configs.SourceConfig,
	page int,
	pageSize int,
	verbose bool,
) ([]map[string]any, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 300
	}

	filters := []map[string]any{
		exactFilter("obs_collection", cfg.ObsCollection),
		exactFilter("dataproduct_type", "image"),
	}
	if strings.TrimSpace(cfg.InstrumentPattern) != "" {
		filters = append(filters, freeTextFilter("instrument_name", cfg.InstrumentPattern))
	}

	req := Request{
		Service:  "Mast.Caom.Filtered",
		Format:   "json",
		Page:     page,
		PageSize: pageSize,
		Params: map[string]any{
			"columns": "*",
			"filters": filters,
		},
		RemoveNullColumns: true,
		RemoveCache:       true,
	}

	var resp Response
	if err := invoke(client, req, &resp, verbose); err != nil {
		return nil, fmt.Errorf("search browse catalog: %w", err)
	}

	return resp.Data, nil
}

// SearchImagesCatalogSync retains a server-side result across pages of one sync.
// A new cache key is used for each new sync and persisted across restarts.
func SearchImagesCatalogSync(client *http.Client, cfg rgb_configs.SourceConfig, page, pageSize int, cacheKey string, verbose bool) ([]map[string]any, error) {
	filters := []map[string]any{
		exactFilter("obs_collection", cfg.ObsCollection),
		exactFilter("dataproduct_type", "image"),
	}
	if strings.TrimSpace(cfg.InstrumentPattern) != "" {
		filters = append(filters, freeTextFilter("instrument_name", cfg.InstrumentPattern))
	}
	req := Request{Service: "Mast.Caom.Filtered", Format: "json", Page: page, PageSize: pageSize,
		Params:            map[string]any{"columns": "*", "filters": filters},
		RemoveNullColumns: true, Timeout: 30, CacheBreaker: cacheKey,
	}
	return pollCatalog(client, req, verbose, time.Sleep)
}

func pollCatalog(client *http.Client, req Request, verbose bool, sleep func(time.Duration)) ([]map[string]any, error) {
	failures := 0
	for poll := 0; poll < 60; poll++ {
		var resp Response
		err := invoke(client, req, &resp, verbose)
		if err != nil {
			failures++
			if !retryableCatalogError(err) || failures >= 6 {
				return nil, fmt.Errorf("catalog page=%d: %w", req.Page, err)
			}
			delay := 5 * time.Second * (1 << (failures - 1))
			if delay > time.Minute {
				delay = time.Minute
			}
			log.Printf("sync retry page=%d failure=%d/6 delay=%s error=%v", req.Page, failures, delay, err)
			sleep(delay)
			continue
		}
		failures = 0
		switch strings.ToUpper(strings.TrimSpace(resp.Status)) {
		case "COMPLETE":
			if resp.Data == nil {
				return nil, fmt.Errorf("catalog page=%d: COMPLETE without data array", req.Page)
			}
			return resp.Data, nil
		case "EXECUTING":
			log.Printf("sync waiting page=%d status=EXECUTING poll=%d/60", req.Page, poll+1)
			sleep(5 * time.Second)
		default:
			return nil, fmt.Errorf("catalog page=%d: MAST status=%q message=%s", req.Page, resp.Status, resp.Msg)
		}
	}
	return nil, fmt.Errorf("catalog page=%d: polling limit exceeded", req.Page)
}

func retryableCatalogError(err error) bool {
	var status *httpStatusError
	if errors.As(err, &status) {
		return status.code == 408 || status.code == 429 || status.code >= 500 && status.code <= 599
	}
	var network net.Error
	return errors.As(err, &network) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}
