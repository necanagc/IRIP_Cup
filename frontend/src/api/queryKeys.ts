export const queryKeys = {
  topic: ['topic'] as const,
  draftCheck: (checkId: string) => ['checks', 'draft', checkId] as const,
  submissionsList: ['submissions', 'list'] as const,
  mySubmission: ['submissions', 'me'] as const,
  submissionDetail: (submissionId: string) => ['submissions', 'detail', submissionId] as const,
  adminStats: ['admin', 'stats'] as const,
}
