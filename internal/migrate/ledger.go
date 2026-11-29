package migrate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/store"
)

// WriteLedger 按当前 items 重新导出 ledger.csv（UTF-8 BOM + CRLF，末尾追加 uid）。
// 返回导出行数。
func WriteLedger(path string, st *store.Store) (int, error) {
	rows, err := st.LoadRows()
	if err != nil {
		return 0, err
	}
	var b strings.Builder
	b.WriteString("\ufeff")
	writeCSV(&b, model.Header)
	for i := range rows {
		uid := rows[i].UID
		if uid == "" {
			uid = model.MediaUID(rows[i].Source, rows[i].SourceID, rows[i].Token)
		}
		vals := append(rows[i].Values(), uid)
		out := make([]string, len(vals))
		for j, v := range vals {
			out[j] = fmt.Sprint(v)
		}
		writeCSV(&b, out)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return 0, err
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		return 0, err
	}
	return len(rows), nil
}

func writeCSV(b *strings.Builder, vals []string) {
	for i, v := range vals {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteByte('"')
		b.WriteString(strings.ReplaceAll(v, `"`, `""`))
		b.WriteByte('"')
	}
	b.WriteString("\r\n")
}
