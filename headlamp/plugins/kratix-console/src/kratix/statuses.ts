/**
 * The status words of a request, the same ones the Slack threads use
 * (promises/shared/notify/status.go). A test compares these with the Go
 * constants so the two cannot drift.
 */
export const STATUS = {
  received: 'received',
  running: 'running',
  waitingForApproval: 'waiting for approval',
  stuck: 'stuck',
  failed: 'failed',
  pushedToGit: 'pushed to Git',
  live: 'live',
} as const;

export type StatusWord = (typeof STATUS)[keyof typeof STATUS];

/**
 * The annotation in which the hub-watcher stores the status it last posted to
 * Slack (promises/shared/notify/hub.go). Headlamp reads it instead of the
 * pipeline Jobs and pods, which the signed-in user may not read.
 */
export const LAST_STATUS_ANNOTATION = 'notify.platform.teknologi.io/last-status';
