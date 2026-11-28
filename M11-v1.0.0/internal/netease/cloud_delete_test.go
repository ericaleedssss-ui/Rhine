package netease

import (
	"context"
	"slices"
	"testing"
)

// Cloud deletion uses uploaded file IDs and removes only the server's confirmed items.
func TestCloudDeleteUploadedFileID(t *testing.T) {
	old := cloudCall
	t.Cleanup(func() { cloudCall = old })
	cloudCall = func(_ context.Context, path string, data map[string]any, out any) error {
		if path != "/api/cloud/del" || data["songIds"] != "[900,901]" {
			t.Fatalf("unexpected request %q %v", path, data)
		}
		return jsonDecode(`{"code":200,"succIds":["900",999],"failIds":[901]}`, out)
	}
	first := (cloudItem{Song: Track{ID: 186016, Name: "晴天"}, SongID: 900}).track()
	second := (cloudItem{Song: Track{ID: first.ID, Name: "晴天"}, SongID: 901}).track()
	drive := &CloudDrive{Songs: []Track{first, second}, Used: 5, files: map[int64]int64{900: 2, 901: 3}}
	id, size := drive.File(first)
	if id != 900 || size != 2 {
		t.Fatalf("first upload file %d, size %d", id, size)
	}
	done, err := CloudDelete(context.Background(), []int64{id, second.CloudFileID})
	if err != nil || !slices.Equal(done, []int64{900}) {
		t.Fatalf("done %v, err %v", done, err)
	}
	drive.Remove(done)
	if len(drive.Songs) != 1 || drive.Songs[0].CloudFileID != 901 || drive.Used != 3 {
		t.Fatalf("drive %+v", drive)
	}
}
