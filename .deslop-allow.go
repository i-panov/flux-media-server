# Existing Go architectural debt suppressed by `deslop-please --allow`.
# field-leak entries are constructor initialization of private synchronization
# and atomic fields, not API leaks. New issues not listed here fail.
# 2026-12-12: services разбит на auth/library/jobs — записи перепривязаны
# к новым путям (те же типы и то же принятое «широкое» состояние пакетов).
field-leak flux/internal/services/jobs/ExtractService::wg
field-leak flux/internal/services/jobs/TranscodeQueue::autoCleanup
field-leak flux/internal/services/jobs/TranscodeQueue::wg
field-leak flux/internal/services/jobs/UploadQueue::wg
wide-directory internal/handlers/
wide-directory internal/models/
wide-directory internal/repository/
wide-directory internal/services/jobs/
wide-directory internal/services/library/
