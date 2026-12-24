package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
)

type layoutItem struct {
	Target string  `json:"target"`
	Name   string  `json:"name"`
	App    string  `json:"app,omitempty"`
	Camera bool    `json:"camera,omitempty"`
	Facing string  `json:"facing,omitempty"`
	Zoom   float64 `json:"zoom,omitempty"`
}

func layoutsPath() string { return filepath.Join(varDir(), "multi_layout.json") }
func handleLayout(w http.ResponseWriter, r *http.Request) {
	if roleOf(r) != "admin" {
		http.Error(w, "administrator required", 403)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method == http.MethodGet {
		items := []layoutItem{}
		if b, e := os.ReadFile(layoutsPath()); e == nil {
			_ = json.Unmarshal(b, &items)
		}
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "items": items})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	var in struct {
		Items []layoutItem `json:"items"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in) != nil || len(in.Items) > 16 {
		http.Error(w, "invalid layout", 400)
		return
	}
	for _, x := range in.Items {
		if !validStreamTarget(x.Target) || len(x.Name) > 100 || x.Zoom < 0 || x.Zoom > 20 {
			http.Error(w, "invalid layout item", 400)
			return
		}
	}
	b, _ := json.MarshalIndent(in.Items, "", "  ")
	tmp := layoutsPath() + ".tmp"
	if os.WriteFile(tmp, b, 0600) != nil || os.Rename(tmp, layoutsPath()) != nil {
		http.Error(w, "save failed", 500)
		return
	}
	json.NewEncoder(w).Encode(map[string]any{"ok": true})
}
