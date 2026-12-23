package imports

import (
	"encoding/json"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"slices"
	"testing"
)

func decode(s string) []arr.Object {
	var rows []arr.Object
	if err := json.Unmarshal([]byte(s), &rows); err != nil {
		panic(err)
	}
	return rows
}
func TestProposal(t *testing.T) {
	queue := decode(`[{"id":3,"episodeId":4,"downloadId":"A","trackedDownloadState":"importBlocked","size":100},{"id":5,"episodeId":2,"downloadId":"A","trackedDownloadState":"importPending","trackedDownloadStatus":"warning","size":200},{"id":9,"downloadId":"B","trackedDownloadState":"importBlocked","status":"delay"}]`)
	downloads := group(queue)
	if len(downloads) != 1 || !slices.Equal(downloads[0].Episodes, []int64{2, 4}) || downloads[0].Size != 200 {
		t.Fatal(downloads)
	}
	rows := decode(`[{"path":"/a.mkv","size":52428800,"series":{"id":2},"seasonNumber":0,"episodes":[{"id":2}],"quality":{"quality":{"id":1}}},{"path":"sample.mp4","size":55000000,"rejections":[{"reason":"ignore"}]}]`)
	p := evaluate(downloads[0], rows, true)
	if !p.Importable || len(p.Uncovered) != 1 || p.Uncovered[0] != 4 {
		t.Fatal(p)
	}
	slices.Reverse(rows)
	if p.Key != evaluate(downloads[0], rows, true).Key {
		t.Fatal("unstable key")
	}
	rows = append(rows, rows[1])
	if evaluate(downloads[0], rows, true).Importable {
		t.Fatal("overlap")
	}
}
