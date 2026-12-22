package catalogsync

import (
	"github.com/PeepFrog/datastsciparser/internal/catalogdb"
	"github.com/PeepFrog/datastsciparser/rgb_configs"
	"path/filepath"
	"testing"
)

func TestCheckpointResume(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.sqlite")
	cfg, err := rgb_configs.GetSourceConfig("jwst")
	if err != nil {
		t.Fatal(err)
	}
	store, err := catalogdb.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	cp, err := loadCheckpoint(store, cfg, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	if cp.NextPage != 1 {
		t.Fatalf("first page=%d", cp.NextPage)
	}
	row, err := catalogdb.NewProductRecord(cfg.Name, map[string]any{"target_name": "example"})
	if err != nil {
		t.Fatal(err)
	}
	cp.NextPage, cp.PagesFetched, cp.RowsFetched, cp.RowsStored = 2, 1, 2, 1
	if err := saveCheckpoint(store, cp, []catalogdb.ProductRecord{row}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = catalogdb.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	resumed, err := loadCheckpoint(store, cfg, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	if resumed.NextPage != 2 || resumed.CacheKey != cp.CacheKey || resumed.RowsStored != 1 {
		t.Fatalf("checkpoint=%+v", resumed)
	}
	if n, err := store.ProductCount(cfg.Name); err != nil || n != 1 {
		t.Fatalf("count=%d error=%v", n, err)
	}
	if _, err := loadCheckpoint(store, cfg, 3, 0); err == nil {
		t.Fatal("changed page size accepted")
	}
}

func TestLegacyResume(t *testing.T) {
	cfg, err := rgb_configs.GetSourceConfig("jwst")
	if err != nil {
		t.Fatal(err)
	}
	store, err := catalogdb.Open(filepath.Join(t.TempDir(), "catalog.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.SetMeta("sync.source", cfg.Name); err != nil {
		t.Fatal(err)
	}
	if err := store.SetMeta("sync.page_size", "1"); err != nil {
		t.Fatal(err)
	}
	row, err := catalogdb.NewProductRecord(cfg.Name, map[string]any{"target_name": "example"})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertProducts([]catalogdb.ProductRecord{row}); err != nil {
		t.Fatal(err)
	}
	if _, err := loadCheckpoint(store, cfg, 1, 3); err == nil {
		t.Fatal("invalid legacy resume accepted")
	}
	cp, err := loadCheckpoint(store, cfg, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if cp.NextPage != 2 || cp.RowsFetched != 1 {
		t.Fatalf("checkpoint=%+v", cp)
	}
}
