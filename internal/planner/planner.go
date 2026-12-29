package planner

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/williswu/tidyport/internal/model"
	"github.com/williswu/tidyport/internal/parser"
	"github.com/williswu/tidyport/internal/scanner"
)

type QualityCandidate struct {
	Signal model.MediaSignal
	Parsed model.ParsedMedia
	Score  float64
}

// QualityScore ranks versions: 2160p > 1080p > 720p > 480p, MKV/MP4 > AVI > RMVB, then larger size/bitrate.
func QualityScore(sig model.MediaSignal) float64 {
	var score float64
	switch strings.ToLower(sig.Resolution) {
	case "2160p":
		score += 400
	case "1080p":
		score += 300
	case "720p":
		score += 200
	case "480p":
		score += 100
	}
	switch strings.ToLower(sig.Ext) {
	case ".mkv", ".mp4":
		score += 50
	case ".avi", ".ts", ".m2ts", ".mov":
		score += 20
	case ".rmvb", ".wmv", ".flv":
		score += 0
	}
	// Add size/bitrate tiebreaker (capped smoothly)
	score += sig.FileSizeMB / 1024.0
	return score
}

func SanitizeFilename(name string) string {
	r := strings.NewReplacer("/", " ", "\\", " ", ":", "：", "*", "", "?", "", "\"", "", "<", "", ">", "", "|", "")
	return strings.TrimSpace(r.Replace(name))
}

func BuildPlan(ctx context.Context, rootPath, kind string, st model.Settings, eng *parser.Engine) (model.Job, []model.Operation, error) {
	jobID := fmt.Sprintf("job-%s", time.Now().Format("20060102-150405"))
	scanRes, err := scanner.Scan(rootPath, st.QuarantineSubdir)
	if err != nil {
		return model.Job{}, nil, err
	}

	quarantineBase := filepath.Join(rootPath, st.QuarantineSubdir, jobID)
	movieRoot := filepath.Join(rootPath, "Movie")
	tvRoot := filepath.Join(rootPath, "电视剧")

	// Parse all scanned videos
	cands := make([]QualityCandidate, 0, len(scanRes.Videos))
	for _, sig := range scanRes.Videos {
		sig = parser.PreClean(sig)
		pm := eng.Parse(ctx, sig, st)
		cands = append(cands, QualityCandidate{
			Signal: sig,
			Parsed: pm,
			Score:  QualityScore(sig),
		})
	}

	// Group movies for quality deduplication:
	// Key = (canonical_zh, release_year, part) so -cd1/-cd2 and remakes of different years are NEVER deduplicated!
	// Exception: if a known mis-scraped year was corrected by Gate 2 (e.g. 黑寡妇 1987 -> 2021), both share key (黑寡妇, 2021, "").
	type groupKey struct {
		mediaType string
		zh        string
		year      int
		season    int
		episode   int
		part      string
	}
	groups := map[groupKey][]QualityCandidate{}
	var extras []QualityCandidate
	for _, c := range cands {
		if c.Parsed.MediaType == "extra" || c.Parsed.IsExtra {
			extras = append(extras, c)
			continue
		}
		k := groupKey{
			mediaType: c.Parsed.MediaType,
			zh:        SanitizeFilename(c.Parsed.CanonicalZH),
			year:      c.Parsed.ReleaseYear,
			season:    c.Parsed.Season,
			episode:   c.Parsed.Episode,
			part:      c.Parsed.Part,
		}
		groups[k] = append(groups[k], c)
	}

	var ops []model.Operation
	var freeMB float64
	seq := 0
	claimedDst := map[string]bool{}
	movieDirMap := map[string]string{} // normalized zh -> target movie dir & stem

	addOp := func(opType, src, dst string, sz int64, nlink uint64, conf float64, reason string) {
		if src == dst {
			return
		}
		if claimedDst[dst] {
			ext := filepath.Ext(dst)
			base := strings.TrimSuffix(dst, ext)
			for i := 2; i < 20; i++ {
				alt := fmt.Sprintf("%s (版本%d)%s", base, i, ext)
				if !claimedDst[alt] {
					dst = alt
					break
				}
			}
		}
		claimedDst[dst] = true
		seq++
		ops = append(ops, model.Operation{
			JobID:      jobID,
			Seq:        seq,
			OpType:     opType,
			SrcPath:    src,
			DstPath:    dst,
			FileSize:   sz,
			Nlink:      nlink,
			Confidence: conf,
			Reason:     reason,
			Selected:   true,
			Status:     "PENDING",
		})
	}

	// Deterministic order over group keys
	keys := make([]groupKey, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].mediaType != keys[j].mediaType {
			return keys[i].mediaType < keys[j].mediaType
		}
		if keys[i].zh != keys[j].zh {
			return keys[i].zh < keys[j].zh
		}
		if keys[i].year != keys[j].year {
			return keys[i].year < keys[j].year
		}
		if keys[i].season != keys[j].season {
			return keys[i].season < keys[j].season
		}
		if keys[i].episode != keys[j].episode {
			return keys[i].episode < keys[j].episode
		}
		return keys[i].part < keys[j].part
	})

	for _, k := range keys {
		list := groups[k]
		sort.Slice(list, func(i, j int) bool {
			return list[i].Score > list[j].Score
		})

		best := list[0]
		var targetDir, targetStem string

		if k.mediaType == "tv" {
			folder := k.zh
			if k.year > 0 {
				folder = fmt.Sprintf("%s (%d)", k.zh, k.year)
			}
			season := k.season
			if season <= 0 {
				season = 1
			}
			targetDir = filepath.Join(tvRoot, folder, fmt.Sprintf("Season %d", season))
			targetStem = fmt.Sprintf("%s - S%02dE%02d", k.zh, season, k.episode)
		} else {
			folder := k.zh
			if k.year > 0 {
				folder = fmt.Sprintf("%s (%d)", k.zh, k.year)
			}
			targetDir = filepath.Join(movieRoot, folder)
			resTag := ""
			if best.Signal.Resolution != "" {
				resTag = " " + best.Signal.Resolution
			}
			targetStem = fmt.Sprintf("%s%s%s", folder, resTag, k.part)
			movieDirMap[k.zh] = filepath.Join(targetDir, targetStem)
		}

		// Best version -> standard path (only in organize_media mode or if path differs)
		if kind != "dedupe_media" {
			dstVid := filepath.Join(targetDir, targetStem+best.Signal.Ext)
			addOp("RENAME_VID", best.Signal.AbsPath, dstVid, best.Signal.FileSizeBytes, best.Signal.Nlink, best.Parsed.Confidence, best.Parsed.Reason)

			// Follow sibling subtitles
			srcDir := filepath.Dir(best.Signal.AbsPath)
			for idx, subName := range best.Signal.SiblingSubtitles {
				subSrc := filepath.Join(srcDir, subName)
				subExt := filepath.Ext(subName)
				tag := ""
				if idx > 0 {
					tag = fmt.Sprintf(".sub%d", idx+1)
				}
				subDst := filepath.Join(targetDir, targetStem+tag+subExt)
				addOp("RESCUE_SUB", subSrc, subDst, 0, 1, best.Parsed.Confidence, "外挂字幕自动跟随主视频")
			}
		}

		// Inferior duplicates -> move to quarantine (NEVER direct delete!)
		for _, dup := range list[1:] {
			qDst := filepath.Join(quarantineBase, "重复低画质版本", dup.Signal.RelPath)
			reason := fmt.Sprintf("画质择优去重：保留 %s (评分%.0f)，隔离低画质/重复版本 (评分%.0f)",
				best.Signal.Filename, best.Score, dup.Score)
			addOp("QUARANTINE_DUPE", dup.Signal.AbsPath, qDst, dup.Signal.FileSizeBytes, dup.Signal.Nlink, dup.Parsed.Confidence, reason)
			freeMB += dup.Signal.FileSizeMB
		}
	}

	// Extras -> move to parent Extras/ or quarantine if loose
	if kind != "dedupe_media" {
		for _, ex := range extras {
			qDst := filepath.Join(quarantineBase, "花絮与短片", ex.Signal.RelPath)
			addOp("QUARANTINE_DUPE", ex.Signal.AbsPath, qDst, ex.Signal.FileSizeBytes, ex.Signal.Nlink, ex.Parsed.Confidence, ex.Parsed.Reason)
		}

		// Rescue orphan subtitles from no-video leftover dirs
		for _, od := range scanRes.OrphanSubDirs {
			cleanDir := parser.StripNoise(od.DirName)
			for zh, targetStemPath := range movieDirMap {
				if zh != "" && strings.Contains(cleanDir, zh) {
					for idx, subSrc := range od.Subtitles {
						subExt := filepath.Ext(subSrc)
						tag := ""
						if idx > 0 {
							tag = fmt.Sprintf(".rescue%d", idx+1)
						}
						subDst := targetStemPath + tag + subExt
						addOp("RESCUE_SUB", subSrc, subDst, 0, 1, 0.90, fmt.Sprintf("从残余目录 %s 抢救孤立外挂字幕", od.DirName))
					}
					break
				}
			}
		}
	}

	job := model.Job{
		ID:              jobID,
		Kind:            kind,
		RootPath:        rootPath,
		Status:          "PLANNED",
		TotalOps:        len(ops),
		EstimatedFreeMB: freeMB,
		CreatedAt:       time.Now().UTC(),
	}
	return job, ops, nil
}
