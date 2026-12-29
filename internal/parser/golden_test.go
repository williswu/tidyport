package parser_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/williswu/tidyport/internal/model"
	"github.com/williswu/tidyport/internal/parser"
	"github.com/williswu/tidyport/internal/planner"
)

func TestGolden12RegressionCases(t *testing.T) {
	eng := parser.NewEngine(nil)
	st := model.Settings{}
	ctx := context.Background()

	// Case 1: [电影天堂www.dy2018.com]sjb爸爸BD中字.rmvb -> 摔跤吧！爸爸 (2016)
	t.Run("01_sjb爸爸", func(t *testing.T) {
		pm := eng.Parse(ctx, model.MediaSignal{
			Filename: "[电影天堂www.dy2018.com]sjb爸爸BD中字.rmvb", Ext: ".rmvb", FileSizeMB: 1300,
		}, st)
		if pm.CanonicalZH != "摔跤吧！爸爸" || pm.ReleaseYear != 2016 || pm.MediaType != "movie" {
			t.Fatalf("got %+v", pm)
		}
	})

	// Case 2: [电影天堂www.dy2018.com]xd联盟HD高清国粤双语中字.mkv -> 侠盗联盟 (2017)
	t.Run("02_xd联盟", func(t *testing.T) {
		pm := eng.Parse(ctx, model.MediaSignal{
			Filename: "[电影天堂www.dy2018.com]xd联盟HD高清国粤双语中字.mkv", Ext: ".mkv", FileSizeMB: 1500,
		}, st)
		if pm.CanonicalZH != "侠盗联盟" || pm.ReleaseYear != 2017 || pm.MediaType != "movie" {
			t.Fatalf("got %+v", pm)
		}
	})

	// Case 3: 大丨风杀/1080P.mp4 -> 大风杀 (2025)
	t.Run("03_大丨风杀", func(t *testing.T) {
		pm := eng.Parse(ctx, model.MediaSignal{
			ParentDir: "大丨风杀", Filename: "1080P.mp4", Ext: ".mp4", FileSizeMB: 2500,
		}, st)
		if pm.CanonicalZH != "大风杀" || pm.ReleaseYear != 2025 || pm.MediaType != "movie" {
			t.Fatalf("got %+v", pm)
		}
	})

	// Case 4: 神奇女侠1984 (1984) -> 神奇女侠1984 (2020)
	t.Run("04_神奇女侠1984", func(t *testing.T) {
		pm := eng.Parse(ctx, model.MediaSignal{
			ParentDir: "神奇女侠1984 (1984)", Filename: "神奇女侠1984 (1984) 1080p.mkv", Ext: ".mkv", FileSizeMB: 2600,
		}, st)
		if pm.CanonicalZH != "神奇女侠1984" || pm.ReleaseYear != 2020 {
			t.Fatalf("got %+v", pm)
		}
	})

	// Case 5: 奥本海默 (2023) 1080P + O.2023.BluRay.1080p.REMUX.mkv (40.6 GB) -> 奥本海默 (2023)
	t.Run("05_奥本海默_O2023", func(t *testing.T) {
		pm := eng.Parse(ctx, model.MediaSignal{
			ParentDir: "奥本海默 (2023) 1080P", Filename: "O.2023.BluRay.1080p.REMUX.mkv", Ext: ".mkv", FileSizeMB: 40628,
		}, st)
		if pm.CanonicalZH != "奥本海默" || pm.ReleaseYear != 2023 {
			t.Fatalf("got %+v", pm)
		}
	})

	// Case 6: A Fan's Guide to Spider-Man Homecoming (2017) 2160p.mkv (17.5 GB) -> 蜘蛛侠：英雄归来 (2017)
	t.Run("06_SpiderMan_FansGuide_Gate", func(t *testing.T) {
		sig := model.MediaSignal{
			ParentDir: "A Fan's Guide to Spider-Man Homecoming (2017)",
			Filename:  "A Fan's Guide to Spider-Man Homecoming (2017) 2160p.mkv",
			Ext:       ".mkv", FileSizeMB: 17512,
		}
		pm := parser.ApplyVerificationGates(sig, model.ParsedMedia{
			CanonicalZH:   "A Fan's Guide to Spider-Man Homecoming",
			CanonicalOrig: "A Fan's Guide to Spider-Man Homecoming",
			ReleaseYear:   2017,
			MediaType:     "movie",
			Confidence:    0.9,
		})
		if pm.CanonicalZH != "蜘蛛侠：英雄归来" || pm.ReleaseYear != 2017 || pm.IsExtra {
			t.Fatalf("got %+v", pm)
		}
	})

	// Case 7: S-三大队2023/花絮2.mp4 (15.9 MB) -> extra
	t.Run("07_三大队花絮_Gate", func(t *testing.T) {
		pm := eng.Parse(ctx, model.MediaSignal{
			ParentDir: "S-三大队2023", Filename: "花絮2.mp4", Ext: ".mp4", FileSizeMB: 15.9,
		}, st)
		if pm.MediaType != "extra" || !pm.IsExtra {
			t.Fatalf("expected extra, got %+v", pm)
		}
	})

	// Case 8: 伊甸园之东/01.mp4..07.mp4 (7 eps) -> 伊甸园之东 (2026) S01E01
	t.Run("08_伊甸园之东_7集", func(t *testing.T) {
		pm := eng.Parse(ctx, model.MediaSignal{
			ParentDir: "伊甸园之东", Filename: "01.mp4", Ext: ".mp4", FileSizeMB: 1900, EpisodeCountInDir: 7, MediaTypeHint: "tv",
		}, st)
		if pm.CanonicalZH != "伊甸园之东" || pm.ReleaseYear != 2026 || pm.MediaType != "tv" || pm.Season != 1 || pm.Episode != 1 {
			t.Fatalf("got %+v", pm)
		}
	})

	// Case 9: 鱿鱼游戏 第三季/鱿鱼游戏第三季01.mp4 -> 鱿鱼游戏 (2021) S03E01
	t.Run("09_鱿鱼游戏_第三季", func(t *testing.T) {
		pm := eng.Parse(ctx, model.MediaSignal{
			ParentDir: "鱿鱼游戏 第三季", Filename: "鱿鱼游戏第三季01.mp4", Ext: ".mp4", FileSizeMB: 1447, EpisodeCountInDir: 6, MediaTypeHint: "tv",
		}, st)
		if pm.CanonicalZH != "鱿鱼游戏" || pm.ReleaseYear != 2021 || pm.Season != 3 || pm.Episode != 1 {
			t.Fatalf("got %+v", pm)
		}
	})

	// Cases 10, 11, 12 tested via Planner to verify dedupe & non-dedupe behavior!
	t.Run("10_11_12_Planner_Parts_Remakes_BlackWidow", func(t *testing.T) {
		tmp := t.TempDir()
		mustWrite := func(rel string, sizeBytes int64) {
			p := filepath.Join(tmp, rel)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			f, err := os.Create(p)
			if err != nil {
				t.Fatal(err)
			}
			_ = f.Truncate(sizeBytes)
			_ = f.Close()
		}

		// Case 10: 感谢你抽烟1 + 2 -> -cd1 / -cd2, NOT deduplicated
		mustWrite("Movie/感谢你抽烟1[www.dygod.com电影天堂].rmvb", 270*1024*1024)
		mustWrite("Movie/感谢你抽烟2[www.dygod.com电影天堂].rmvb", 254*1024*1024)

		// Case 11: 美女与野兽 (1991) + (2017) -> NOT deduplicated
		mustWrite("Movie/美女与野兽 (1991)/美女与野兽 (1991) 1080p.mkv", 8000*1024*1024)
		mustWrite("Movie/美女与野兽 (2017)/美女与野兽 (2017).mkv", 1600*1024*1024)

		// Case 12: 黑寡妇 (1987) 720p (2.8GB) + 黑寡妇 (2021) 2160p (23.5GB) -> keep 2160p, quarantine 720p!
		mustWrite("Movie/黑寡妇 (1987)/黑寡妇 (1987) 720p.mp4", 2800*1024*1024)
		mustWrite("Movie/黑寡妇 (2021)/黑寡妇 (2021) 2160p.mkv", 23500*1024*1024)

		_, ops, err := planner.BuildPlan(ctx, tmp, "organize_media", model.Settings{QuarantineSubdir: "_待清理_隔离区"}, eng)
		if err != nil {
			t.Fatal(err)
		}

		var gotCD1, gotCD2, gotBWQuarantine, badBeastQuarantine bool
		for _, op := range ops {
			if op.OpType == "RENAME_VID" && strings.Contains(op.DstPath, "感谢你抽烟 (2005)-cd1.rmvb") {
				gotCD1 = true
			}
			if op.OpType == "RENAME_VID" && strings.Contains(op.DstPath, "感谢你抽烟 (2005)-cd2.rmvb") {
				gotCD2 = true
			}
			if op.OpType == "QUARANTINE_DUPE" && strings.Contains(op.SrcPath, "黑寡妇 (1987)") {
				gotBWQuarantine = true
			}
			if op.OpType == "QUARANTINE_DUPE" && strings.Contains(op.SrcPath, "美女与野兽") {
				badBeastQuarantine = true
			}
		}
		if !gotCD1 || !gotCD2 {
			t.Fatalf("Case 10 failed: expected both -cd1 and -cd2 renamed, ops=%+v", ops)
		}
		if badBeastQuarantine {
			t.Fatalf("Case 11 failed: 美女与野兽 1991 and 2017 should NOT be deduplicated")
		}
		if !gotBWQuarantine {
			t.Fatalf("Case 12 failed: expected 黑寡妇 (1987) quarantined, ops=%+v", ops)
		}
	})
}
