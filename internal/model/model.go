package model

import "time"

type Settings struct {
	LLMBaseURL               string `json:"llm_base_url"`
	LLMModel                 string `json:"llm_model"`
	LLMAPIKey                string `json:"llm_api_key,omitempty"`
	LLMAPIKeySet             bool   `json:"llm_api_key_set"`
	TMDBAPIKey               string `json:"tmdb_api_key,omitempty"`
	TMDBAPIKeySet            bool   `json:"tmdb_api_key_set"`
	MediaRoot                string `json:"media_root"`
	QuarantineSubdir         string `json:"quarantine_subdir"`
	InstanceID               string `json:"instance_id,omitempty"`
	UpdateCheckEnabled       bool   `json:"update_check_enabled"`
	UpdateCheckDisabledByEnv bool   `json:"update_check_disabled_by_env,omitempty"`
	ScheduleEnabled          bool   `json:"schedule_enabled"`
	ScheduleIntervalHours    int    `json:"schedule_interval_hours"`
	ScheduleMode             string `json:"schedule_mode"`
	LastScheduleAt           string `json:"last_schedule_at,omitempty"`
	LastScheduleSummary      string `json:"last_schedule_summary,omitempty"`
	WebhookType              string `json:"webhook_type"`
	WebhookURL               string `json:"webhook_url,omitempty"`
	WebhookURLSet            bool   `json:"webhook_url_set"`
	TelegramChatID           string `json:"telegram_chat_id,omitempty"`
}

type MediaSignal struct {
	AbsPath           string   `json:"abs_path"`
	RelPath           string   `json:"rel_path"`
	Filename          string   `json:"filename"`
	ParentDir         string   `json:"parent_dir"`
	Ext               string   `json:"ext"`
	FileSizeBytes     int64    `json:"file_size_bytes"`
	FileSizeMB        float64  `json:"file_size_mb"`
	DurationMin       float64  `json:"duration_min"`
	Nlink             uint64   `json:"nlink"`
	Inode             uint64   `json:"inode"`
	SiblingSubtitles  []string `json:"sibling_subtitles"`
	EpisodeCountInDir int      `json:"episode_count_in_dir"`
	MediaTypeHint     string   `json:"media_type_hint"` // "movie" | "tv" | ""
	Resolution        string   `json:"resolution"`
	Part              string   `json:"part"` // "-cd1", "-cd2", etc.
	SeasonHint        int      `json:"season_hint"`
	EpisodeHint       int      `json:"episode_hint"`
	IsExtraHint       bool     `json:"is_extra_hint"`
}

type OrphanSubDir struct {
	AbsDir    string   `json:"abs_dir"`
	RelDir    string   `json:"rel_dir"`
	DirName   string   `json:"dir_name"`
	Subtitles []string `json:"subtitles"`
}

type ParsedMedia struct {
	CanonicalZH   string  `json:"canonical_zh"`
	CanonicalOrig string  `json:"canonical_orig"`
	ReleaseYear   int     `json:"release_year"`
	MediaType     string  `json:"media_type"` // "movie" | "tv" | "extra"
	TMDBID        int     `json:"tmdb_id,omitempty"`
	DoubanID      string  `json:"douban_id,omitempty"`
	Season        int     `json:"season,omitempty"`
	Episode       int     `json:"episode,omitempty"`
	Part          string  `json:"part,omitempty"`
	IsExtra       bool    `json:"is_extra"`
	Confidence    float64 `json:"confidence"`
	Reason        string  `json:"reason"`
}

type Job struct {
	ID              string     `json:"id"`
	Kind            string     `json:"kind"` // "organize_media" | "dedupe_media"
	RootPath        string     `json:"root_path"`
	Status          string     `json:"status"` // "PLANNED" | "APPLYING" | "APPLIED" | "PARTIAL" | "ROLLED_BACK"
	TotalOps        int        `json:"total_ops"`
	AppliedOps      int        `json:"applied_ops"`
	EstimatedFreeMB float64    `json:"estimated_free_mb"`
	CreatedAt       time.Time  `json:"created_at"`
	AppliedAt       *time.Time `json:"applied_at,omitempty"`
	RolledBackAt    *time.Time `json:"rolled_back_at,omitempty"`
}

type Operation struct {
	ID         int64      `json:"id"`
	JobID      string     `json:"job_id"`
	Seq        int        `json:"seq"`
	OpType     string     `json:"op_type"` // "RENAME_VID" | "RESCUE_SUB" | "QUARANTINE_DUPE" | "QUARANTINE_DIR"
	SrcPath    string     `json:"src_path"`
	DstPath    string     `json:"dst_path"`
	FileSize   int64      `json:"file_size"`
	Nlink      uint64     `json:"nlink"`
	Confidence float64    `json:"confidence"`
	Reason     string     `json:"reason"`
	Selected   bool       `json:"selected"`
	Status     string     `json:"status"` // "PENDING" | "APPLIED" | "FAILED" | "SKIPPED" | "UNDONE"
	ErrorMsg   string     `json:"error_msg,omitempty"`
	ExecutedAt *time.Time `json:"executed_at,omitempty"`
}

type QuarantineBatch struct {
	JobID       string   `json:"job_id"`
	Path        string   `json:"path"`
	FileCount   int      `json:"file_count"`
	TotalSizeMB float64  `json:"total_size_mb"`
	SampleFiles []string `json:"sample_files"`
}
