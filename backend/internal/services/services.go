// Package services — фасад над подпакетами auth, library и jobs.
//
// Разбиение (2026-12-12): пакет services вырос до 28 файлов с плотными
// unexported-связями. Теперь:
//   - auth — OTP-хранилище и JWT;
//   - library — сканер, watcher, streamer, превью, метаданные файлов,
//     проверки путей и дисковые утилиты (не зависит от очередей);
//   - jobs — очереди upload/transcode/extract, нарезка клипов, media-loader,
//     импорт сериалов (импортирует library).
//
// Фасад оставлен, чтобы не переписывать импорты во всех хендлерах и app:
// он реэкспортирует публичный API подпакетов алиасами и переменными-функциями.
// Новый код должен импортировать конкретный подпакет напрямую.
package services

import (
	"flux/internal/services/auth"
	"flux/internal/services/jobs"
	"flux/internal/services/library"
)

// auth
type (
	OTPStore          = auth.OTPStore
	OTPStoreInterface = auth.OTPStoreInterface
	JWTService        = auth.JWTService
	JWTManager        = auth.JWTManager
	StreamSigner      = auth.StreamSigner
)

var (
	NewOTPStore           = auth.NewOTPStore
	NewJWTService         = auth.NewJWTService
	NewStreamSigner       = auth.NewStreamSigner
	ErrOTPStoreFull       = auth.ErrOTPStoreFull
	ErrOTPTooManyAttempts = auth.ErrOTPTooManyAttempts
)

const MaxOTPAttempts = auth.MaxOTPAttempts

// library
type (
	ScannerService          = library.ScannerService
	ScannerInterface        = library.ScannerInterface
	ScanStatus              = library.ScanStatus
	StreamerService         = library.StreamerService
	StreamerInterface       = library.StreamerInterface
	WatcherService          = library.WatcherService
	ThumbnailService        = library.ThumbnailService
	ThumbnailQueueService   = library.ThumbnailQueueService
	MediaMaintenanceService = library.MediaMaintenanceService
	MaintenanceState        = library.MaintenanceState
	MetadataExtractor       = library.MetadataExtractor
	FileMetadata            = library.FileMetadata
)

var (
	NewScannerService          = library.NewScannerService
	NewStreamerService         = library.NewStreamerService
	NewWatcherService          = library.NewWatcherService
	NewThumbnailService        = library.NewThumbnailService
	NewThumbnailQueueService   = library.NewThumbnailQueueService
	NewMediaMaintenanceService = library.NewMediaMaintenanceService
	NewMetadataExtractor       = library.NewMetadataExtractor

	BackfillVideoDimensions = library.BackfillVideoDimensions
	DetermineMediaType      = library.DetermineMediaType
	DiskUsage               = library.DiskUsage
	ImageExtBySignature     = library.ImageExtBySignature
	IsAllowedExtension      = library.IsAllowedExtension
	IsSubPath               = library.IsSubPath
	MimeTypeByExt           = library.MimeTypeByExt
	ResolveAllowedFile      = library.ResolveAllowedFile
	SanitizeFilename        = library.SanitizeFilename
	ValidateContentDirs     = library.ValidateContentDirs

	ErrInvalidFilename = library.ErrInvalidFilename
	ErrInvalidDirname  = library.ErrInvalidDirname
	ErrScanInProgress  = library.ErrScanInProgress
)

// jobs
type (
	UploadQueue           = jobs.UploadQueue
	UploadJobInput        = jobs.UploadJobInput
	UploadJobStatus       = jobs.UploadJobStatus
	TranscodeQueue        = jobs.TranscodeQueue
	TranscodeWorkerConfig = jobs.TranscodeWorkerConfig
	TranscodeJobStatus    = jobs.TranscodeJobStatus
	OriginalInfo          = jobs.OriginalInfo
	ExtractService        = jobs.ExtractService
	ClipService           = jobs.ClipService
	MediaLoader           = jobs.MediaLoader
	MediaLoaderJob        = jobs.MediaLoaderJob
	MediaLoaderRequest    = jobs.MediaLoaderRequest
	ImportService         = jobs.ImportService
	ImportRequest         = jobs.ImportRequest
	ImportSelection       = jobs.ImportSelection
)

var (
	NewUploadQueue        = jobs.NewUploadQueue
	NewTranscodeQueue     = jobs.NewTranscodeQueue
	NewExtractService     = jobs.NewExtractService
	NewClipService        = jobs.NewClipService
	NewMediaLoader        = jobs.NewMediaLoader
	NewImportService      = jobs.NewImportService
	NewSystemFFmpegRunner = jobs.NewSystemFFmpegRunner
	EstimateTranscodeETA  = jobs.EstimateTranscodeETA
	ValidSubtitleLang     = jobs.ValidSubtitleLang

	ErrUploadQueueFull       = jobs.ErrUploadQueueFull
	ErrUploadJobNotFound     = jobs.ErrUploadJobNotFound
	ErrUploadJobDone         = jobs.ErrUploadJobDone
	ErrTranscodeJobNotFound  = jobs.ErrTranscodeJobNotFound
	ErrTranscodeJobDone      = jobs.ErrTranscodeJobDone
	ErrTranscodeJobNotFailed = jobs.ErrTranscodeJobNotFailed
	ErrTranscodeConflict     = jobs.ErrTranscodeConflict
	ErrInsufficientSpace     = jobs.ErrInsufficientSpace
	ErrDestinationExists     = jobs.ErrDestinationExists
	ErrExtractQueueFull      = jobs.ErrExtractQueueFull
	ErrExtractJobNotFound    = jobs.ErrExtractJobNotFound
	ErrExtractJobDone        = jobs.ErrExtractJobDone
	ErrClipBusy              = jobs.ErrClipBusy
	ErrClipInvalidRange      = jobs.ErrClipInvalidRange
	ErrClipUnsupported       = jobs.ErrClipUnsupported
	ErrMediaLoaderDisabled   = jobs.ErrMediaLoaderDisabled
	ErrMediaLoaderJobGone    = jobs.ErrMediaLoaderJobGone
)

const (
	DefaultUploadQueueWorkers  = jobs.DefaultUploadQueueWorkers
	DefaultUploadQueueLimit    = jobs.DefaultUploadQueueLimit
	DefaultExtractQueueWorkers = jobs.DefaultExtractQueueWorkers
	DefaultExtractQueueLimit   = jobs.DefaultExtractQueueLimit

	UploadJobDone      = jobs.UploadJobDone
	UploadJobError     = jobs.UploadJobError
	UploadJobDuplicate = jobs.UploadJobDuplicate

	TranscodeTaskQueued     = jobs.TranscodeTaskQueued
	TranscodeTaskProcessing = jobs.TranscodeTaskProcessing
	TranscodeTaskDone       = jobs.TranscodeTaskDone
	TranscodeTaskError      = jobs.TranscodeTaskError
	TranscodeTaskCancelled  = jobs.TranscodeTaskCancelled
	TranscodeTerminalTTL    = jobs.TranscodeTerminalTTL

	ExtractJobDone       = jobs.ExtractJobDone
	ExtractJobProcessing = jobs.ExtractJobProcessing
)
