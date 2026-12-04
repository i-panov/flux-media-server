# Existing Go architectural debt suppressed by `deslop-please --allow`.
# field-leak entries are constructor initialization of private synchronization
# and atomic fields, not API leaks. New issues not listed here fail.
field-leak flux/internal/services/ExtractService::wg
field-leak flux/internal/services/TranscodeQueue::autoCleanup
field-leak flux/internal/services/TranscodeQueue::wg
field-leak flux/internal/services/UploadQueue::wg
wide-directory internal/handlers/
wide-directory internal/models/
wide-directory internal/repository/
wide-directory internal/services/
