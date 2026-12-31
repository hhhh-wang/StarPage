export type AdminProfile = {
  id: string;
  username: string;
  displayName: string;
  role: string;
  status: string;
  twoFactor: boolean;
  twoFactorMode?: 'off' | 'enrollment' | 'totp';
  lastLoginAt?: string;
  lastLoginIp?: string;
  createdAt: string;
  updatedAt: string;
  sessionVersion?: number;
  permissions: string[];
  dataScope: string;
};

export type AdminSession = {
  accessToken: string;
  refreshToken?: string;
  expiresAt: string;
  admin: AdminProfile;
  permissions: string[];
};

export type AdminMFAStatus = {
  enabled: boolean;
  required: boolean;
  needsMigration: boolean;
  enrolledAt?: string;
  enrollmentId?: string;
  enrollmentStatus?: 'pending' | 'consumed' | 'canceled' | 'expired';
  expiresAt?: string;
};

export type AdminMFASetup = {
  enrollmentId: string;
  token: string;
  secret: string;
  account: string;
  issuer: string;
  expiresAt: string;
};

export type AdminMFASetupResponse = { mfaSetup: AdminMFASetup };
export type AdminLoginResult = AdminSession | AdminMFASetupResponse;

export type AdminAccountRow = {
  admin: AdminProfile;
};

export type TrendPoint = {
  date: string;
  users: number;
  works: number;
  revenueCents?: number;
  jobs: number;
};

export type AnalyticsReport = {
  generatedAt: string;
  cohorts: Array<{
    date: string;
    newUsers: number;
    retainedD1: number;
    retainedD7: number;
    retentionD1: number;
    retentionD7: number;
    d1Ready: boolean;
    d7Ready: boolean;
  }>;
  funnel: {
    registered: number;
    createdWork: number;
    generated: number;
    published: number;
    paid: number;
    workRate: number;
    generateRate: number;
    publishRate: number;
    payRate: number;
  };
  costs: Array<{
    capability: string;
    jobs: number;
    failedJobs: number;
    pointsCost: number;
    costMicros: number;
    averageMillis: number;
    durationSamples: number;
  }>;
  totalCostMicros: number;
  revenueCents: number;
  grossMarginCents: number;
  grossMarginRate: number;
  averageJobMillis: number;
  slowJobs: number;
  eventCount7d: number;
  activeUsers7d: number;
  durationSamples: number;
};

type CostSource = 'reported' | 'estimated' | 'local' | 'fallback' | 'mixed';

export type JobAttempt = {
  attempt: number;
  provider: string;
  model: string;
  status: string;
  startedAt: string;
  completedAt?: string;
  timeoutSeconds?: number;
  timedOut?: boolean;
  costMicros: number;
  costSource?: CostSource;
  error?: string;
};

export type Job = {
  requestId?: string;
  retryOf?: string;
  retryRequestKey?: string;
  costMicros?: number;
  costSource?: CostSource;
  attemptHistory?: JobAttempt[];
  id: string;
  ownerId: string;
  workId?: string;
  capability: string;
  provider: string;
  model: string;
  status: string;
  progress: number;
  stage: string;
  input: Record<string, unknown>;
  output?: Record<string, unknown>;
  cost: number;
  originalCost: number;
  error?: string;
  deadLetter?: boolean;
  attempts: number;
  queueName: string;
  createdAt: string;
  startedAt?: string;
  completedAt?: string;
};

export type AdminJobList = { items: Job[]; total: number; page: number; pageSize: number };
export type AdminJobEstimate = {cost:number;originalCost:number;balance:number;held:number;model:string;provider:string;canRun:boolean;sufficient:boolean;blockedReason?:string};

export type AuditLog = {
  id: string;
  actorId: string;
  actorName: string;
  actorType: string;
  action: string;
  resourceType: string;
  resourceId: string;
  summary: string;
  before?: Record<string, unknown>;
  after?: Record<string, unknown>;
  ip?: string;
  requestId?: string;
  createdAt: string;
};

export type Dashboard = {
  users: number;
  newUsers: number;
  works: number;
  publishedWorks: number;
  jobs: number;
  failedJobs: number;
  succeededJobs: number;
  queuedJobs: number;
  runningJobs: number;
  canceledJobs: number;
  revenueCents?: number;
  orders?: number;
  pendingReviews: number;
  openReports: number;
  pointsSpent?: number;
  trend: TrendPoint[];
  recentJobs?: Array<Pick<Job, 'id' | 'capability' | 'status' | 'cost' | 'createdAt'>>;
  recentAudits?: Array<Pick<AuditLog, 'id' | 'actorName' | 'actorType' | 'action' | 'resourceType' | 'summary' | 'createdAt'>>;
};

export type User = {
  id: string;
  phone: string;
  email?: string;
  nickname: string;
  avatarUrl?: string;
  bio?: string;
  role: string;
  status: string;
  kidMode: boolean;
  minor: boolean;
  inviteCode?: string;
  organizationId?: string;
  createdAt: string;
  updatedAt: string;
  lastLoginAt?: string;
  consecutiveCheckinDays: number;
  rateLimitedUntil?: string;
  rateLimitReason?: string;
};

export type Account = {
  userId: string;
  balance: number;
  held: number;
  lifetimeEarned: number;
  lifetimeSpent: number;
  expiringSoon: number;
  updatedAt: string;
};

export type Subscription = {
  id: string;
  userId: string;
  planId: string;
  planName: string;
  status: string;
  startsAt: string;
  expiresAt: string;
  autoRenew: boolean;
};

export type Plan = {
  id: string;
  name: string;
  tagline: string;
  priceCents: number;
  originalPriceCents: number;
  period: string;
  level: number;
  monthlyPoints?: number;
  benefits: string[];
  highlight: boolean;
  enabled: boolean;
  badge?: string;
};

export type UserRow = {
  user: User;
  account: Account;
  subscription?: Subscription;
  plan?: Plan;
  workCount: number;
  publishedWorks: number;
};

export type UserSession = {
  id: string;
  device: string;
  ip: string;
  location: string;
  userAgent?: string;
  lastActive: string;
  createdAt: string;
};

export type Work = {
  seriesId?: string;
  id: string;
  ownerId: string;
  ownerName: string;
  type: string;
  title: string;
  subtitle?: string;
  coverUrl: string;
  style: string;
  ratio: string;
  language: string;
  ageRange: string;
  tags: string[] | null;
  status: string;
  pageCount: number;
  likeCount: number;
  favoriteCount: number;
  viewCount: number;
  createdAt: string;
  updatedAt: string;
  publishedAt?: string;
  deletedAt?: string;
};

export type AdminPublication = {
  id: string; workId: string; kind: string; title: string; summary: string; status: string;
  authorId: string; authorName: string; coverUrl: string; revision: number;
  createdAt: string; publishedAt?: string; pages: import('@starpage/document-schema').BookPage[];
};
export type AdminWorkDetail = {
  work: Work; book?: import('@starpage/document-schema').Book; document?: import('@starpage/document-schema').BookDocument;
  video?: { script: string; summary: string; shots: Array<{ id: string; narration: string; imageUrl: string; duration: number }> };
  cardSet?: { cards: Array<{ id: string; name: string; imageUrl: string; backstory: string }> };
  publication?: AdminPublication; publicPublicationId?: string; restorablePublicationId?: string;
};

export type ReviewItem = {
	 machineStatus?: 'queued' | 'running' | 'succeeded' | 'failed' | 'canceled' | '';
	 machineTaskId?: string;
  id: string;
  publicationId: string;
  workId: string;
  title: string;
  coverUrl: string;
  authorName: string;
  status: string;
  risk: string;
  reason?: string;
  submittedAt: string;
  reviewedAt?: string;
  reviewerName?: string;
};

export type Report = {
  id: string;
  reporterId: string;
  reporterName: string;
  publicationId: string;
  publicationTitle: string;
  workId: string;
  reason: string;
  detail: string;
  evidence?: string[];
  status: string;
  resolution?: string;
  createdAt: string;
  updatedAt: string;
  resolvedAt?: string;
};

export type ModerationItem = {
  id: string;
  assetId: string;
  ownerId: string;
  ownerName: string;
  kind: string;
  name: string;
  url: string;
  mimeType: string;
  size: number;
  risk: string;
  status: string;
  reason?: string;
  createdAt: string;
  reviewedAt?: string;
  reviewerName?: string;
};

export type Order = {
  id: string;
  userId: string;
  userName?: string;
  kind: string;
  productId: string;
  productName: string;
  amountCents: number;
  originalAmountCents?: number;
  discountCents?: number;
  couponCode?: string;
  points?: number;
  status: string;
  paymentMethod: string;
  channelTradeNo?: string;
  createdAt: string;
  paidAt?: string;
  refundedAt?: string;
  refundReason?: string;
  refundRequestedAt?: string;
  refundRequestReason?: string;
  refundFirstApprovedById?: string;
  refundFirstApprovedBy?: string;
  refundFirstApprovedAt?: string;
  refundFirstApprovalNote?: string;
  refundReviewedAt?: string;
  refundReviewedBy?: string;
  refundReviewNote?: string;
};

export type Invoice = {
  id: string;
  userId: string;
  orderId: string;
  title: string;
  taxNumber: string;
  email: string;
  amountCents: number;
  status: string;
  fileUrl?: string;
  deliveryType?: string;
  trackingNo?: string;
  voidReason?: string;
  voidedAt?: string;
  deliveredAt?: string;
  createdAt: string;
  issuedAt?: string;
};

export type PrintOrder = {
  id: string;
  billingOrderId: string;
  requestKey?: string;
  userId: string;
  workId: string;
  publicationId: string;
  productId: string;
  productName: string;
  title: string;
  coverUrl: string;
  recipient: string;
  phone: string;
  addressText: string;
  copies: number;
  pageCount: number;
  amountCents: number;
  status: string;
  trackingCompany?: string;
  trackingNo?: string;
  paidAt?: string;
  productionAt?: string;
  shippedAt?: string;
  completedAt?: string;
  createdAt: string;
};

export type PointsReconciliation = {
  userId: string;
  nickname: string;
  balance: number;
  held: number;
  ledgerBalance: number;
  ledgerHeld: number;
  granted: number;
  reserved: number;
  settled: number;
  released: number;
  refunded: number;
  adjusted: number;
  expired: number;
  entryCount: number;
  balanceMatches: boolean;
  heldMatches: boolean;
  checkedAt: string;
  discrepancyNote?: string;
};

export type InviteRecord = {
  id: string;
  code: string;
  inviterId: string;
  inviteeId?: string;
  status: string;
  reward: number;
  device?: string;
  ip?: string;
  userAgent?: string;
  risk?: string;
  reason?: string;
  reviewedBy?: string;
  reviewedAt?: string;
  createdAt: string;
  acceptedAt?: string;
};

export type PricingRule = {
  capability: string;
  name: string;
  points: number;
  memberPoints: number;
  unit: string;
  version: number;
  updatedAt: string;
  updatedBy: string;
  modelPrices?: Record<string, { points: number; memberPoints: number }>;
  resolutionPrices?: Record<string, { points: number; memberPoints: number }>;
};

export type PricingVersion = {
  modelPrices?: Record<string, { points: number; memberPoints: number }>;
  resolutionPrices?: Record<string, { points: number; memberPoints: number }>;
  id: string;
  capability: string;
  version: number;
  points: number;
  memberPoints: number;
  note: string;
  createdBy: string;
  createdAt: string;
};

export type Coupon = {
  id: string;
  code: string;
  name: string;
  kind: "fixed" | "percent";
  value: number;
  minAmountCents: number;
  maxDiscountCents: number;
  startsAt?: string;
  endsAt?: string;
  totalQuota: number;
  perUserLimit: number;
  usedCount: number;
  enabled: boolean;
  createdAt: string;
  updatedAt: string;
};

export type Channel = {
  id: string;
  code: string;
  name: string;
  contact: string;
  commissionPercent: number;
  enabled: boolean;
  users: number;
  paidOrders: number;
  salesCents: number;
  commissionCents: number;
  createdAt: string;
  updatedAt: string;
};

export type Provider = {
  id: string;
  name: string;
  kind: string;
  baseUrl: string;
  keyConfigured: boolean;
  status: string;
  priority: number;
  capacity: number;
  models: string[];
  lastCheckedAt: string;
  circuitState?: "closed" | "open" | "half_open";
  circuitFailures?: number;
  circuitOpenedAt?: string;
  circuitRetryAt?: string;
};

export type ModelInfo = {
  id: string;
  providerId: string;
  name: string;
  capabilities: string[];
  enabled: boolean;
  weight: number;
  upstreamCostMicros: number;
};

export type OfficialPreset = {
  id: string;
  name: string;
  description: string;
  prompt: string;
  official: boolean;
  toolKey?: string;
  createdAt: string;
};

export type AdminCardTheme = {
  id: string;
  name: string;
  faction: string;
  description: string;
  coverUrl: string;
  color: string;
  tags: string[];
  prompt: string;
  version: number;
  enabled: boolean;
  createdAt: string;
  updatedAt: string;
};

export type Article = {
  id: string;
  revision: number;
  liveRevision?: number;
  liveSlug?: string;
  liveTitle?: string;
  type: string;
  title: string;
  slug: string;
  summary: string;
  content: string;
  coverUrl: string;
  tags: string[];
  status: string;
  scheduledAt?: string;
  seoKeywords?: string;
  authorId?: string;
  authorName?: string;
  submittedAt?: string;
  reviewedAt?: string;
  reviewedBy?: string;
  reviewNote?: string;
  createdAt: string;
  publishedAt: string;
  updatedAt: string;
};

export type ArticleInput =
  | (Pick<Article, 'title'> & Partial<Pick<Article, 'type' | 'slug' | 'summary' | 'content' | 'coverUrl' | 'tags' | 'status' | 'seoKeywords'>> & {
      scheduledAt?: string | null;
      expectedUpdatedAt?: string;
      withdrawPublished?: false;
    })
  | { withdrawPublished: true; expectedUpdatedAt: string };

export type ArticleReviewInput = {
  action: 'approve' | 'reject';
  note: string;
  expectedUpdatedAt: string;
  expectedRevision?: number;
};

export type Activity = {
  id: string;
  title: string;
  coverUrl: string;
  level: string;
  kind: string;
  summary: string;
  content: string;
  location: string;
  startAt: string;
  endAt: string;
  signupCount: number;
  capacity: number;
  status: string;
  featured: boolean;
  allowSubmissions: boolean;
  judgingCriteria?: string;
};

export type ActivitySignup = {
  id: string;
  activityId: string;
  userId?: string;
  name: string;
  school?: string;
  contact: string;
  phone: string;
  status: "pending" | "approved" | "rejected" | "waitlisted";
  note?: string;
  reviewNote?: string;
  createdAt: string;
  updatedAt: string;
};

export type ActivitySignupReviewInput = { status: 'approved' | 'rejected' | 'waitlisted'; note: string; expectedUpdatedAt?: string };
export type ActivitySubmissionReviewInput = { status: 'pending' | 'approved' | 'rejected'; note: string; expectedUpdatedAt?: string };
export type ActivityScoreInput = { score: number; comment?: string; expectedUpdatedAt?: string };

export type ActivityJudgeScore = {
  judgeId: string;
  judgeName: string;
  score: number;
  comment?: string;
  createdAt: string;
  updatedAt: string;
};

export type ActivitySubmission = {
  id: string;
  activityId: string;
  userId: string;
  userName: string;
  publicationId: string;
  workId: string;
  title: string;
  coverUrl: string;
  status: "pending" | "approved" | "rejected";
  note?: string;
  reviewNote?: string;
  averageScore: number;
  judgeCount: number;
  scores?: ActivityJudgeScore[];
  createdAt: string;
  updatedAt: string;
};

export type AdminTag = {
  id: string;
  name: string;
  category: string;
  color: string;
  enabled: boolean;
  sort: number;
  usageCount: number;
  createdAt: string;
  updatedAt: string;
};

export type Feedback = {
  id: string;
  userId: string;
  userName: string;
  content: string;
  contact: string;
  images: string[];
  status: string;
  reply?: string;
  replies?: Array<{ body: string; actorName: string; createdAt: string }>;
  createdAt: string;
  updatedAt: string;
};

export type Banner = {
  id: string;
  title: string;
  subtitle: string;
  imageUrl: string;
  link: string;
  placement: string;
  sort: number;
  enabled: boolean;
};

export type Topic = {
  id: string;
  title: string;
  description: string;
  coverUrl: string;
  workIds: string[];
  sort: number;
  enabled: boolean;
  createdAt: string;
  updatedAt: string;
};

export type Notice = {
  id: string;
  title: string;
  body: string;
  level: string;
  link?: string;
  createdAt: string;
};

export type FAQ = {
  id: string;
  category: string;
  question: string;
  answer: string;
  sort: number;
};

export type FeatureFlag = {
  key: string;
  name: string;
  description: string;
  enabled: boolean;
  scope: string;
  rollout: number;
  tenantIds: string[];
  environments: string[];
  updatedAt: string;
  updatedBy: string;
};

export type ExportJob = {
  id: string;
  table: string;
  status: "queued" | "running" | "succeeded" | "failed";
  fileName?: string;
  size: number;
  artifactId?: string;
  archiveUrl?: string;
  archiveRequested?: boolean;
  error?: string;
  createdBy: string;
  createdAt: string;
  startedAt?: string;
  completedAt?: string;
  createdAdminId?: string;
  requestKey?: string;
};

export type Organization = {
  id: string;
  name: string;
  code: string;
  contact: string;
  phone: string;
  brandColor: string;
  status: string;
  quotaPoints: number;
  usedPoints: number;
  storageQuotaMb: number;
  planId?: string;
  planName?: string;
  planExpiresAt?: string;
  createdAt: string;
  updatedAt: string;
};

export type SiteSettings = { siteName:string; supportEmail:string; supportPhone:string; icpNumber:string; agreementVersion:string; uploadMaxMb:number; pointsValidityDays:number; allowRegistration:boolean; maintenanceMode:boolean; maintenanceNotice:string; paymentMethods:string[]; paymentNotice:string; shareEnabled:boolean; shareChannels:string[]; shareMessageTemplate:string; updatedAt:string; updatedBy:string };
export type NotificationTemplate = { id:string; name:string; title:string; body:string; link:string; kind:string; createdBy:string; createdAt:string; updatedAt:string; createdAdminId?:string; requestKey?:string };
export type NotificationBroadcast = { id:string; title:string; body:string; link:string; audience:'all'|'active'|'members'|'selected'; userIds?:string[]; channels:string[]; status:'scheduled'|'sent'|'failed'|'canceled'; recipients:number; externalQueued:number; externalSkipped:number; delivery?:{pending:number;delivered:number;failed:number;skipped:number}; requestId?:string; createdBy:string; createdAdminId?:string; requestKey?:string; createdAt:string; updatedAt:string; scheduledAt?:string; sentAt?:string; error?:string };

export type AdminCourse = {
  id: string;
  schoolId?: string;
  title: string;
  summary: string;
  coverUrl: string;
  grade: string;
  category: string;
  level: string;
  lessonCount: number;
  durationMinutes: number;
  teacherName: string;
  teacherTitle: string;
  studentCount: number;
  rating: number;
  featured: boolean;
  status: string;
  createdAt: string;
  updatedAt?: string;
  lessons?: Array<{ id: string; title: string; summary: string; durationMinutes: number; content: string; videoUrl?: string; sort: number }>;
};

export type AdminCourseRow = {
  course: AdminCourse;
  schoolName: string;
};

export type AdminCourseSchool = {
  id: string;
  name: string;
  code: string;
};

export type AdminLearningOrgRow = {
  organizationId: string;
  organization: string;
  code: string;
  students: number;
  teachers: number;
  activeWeek: number;
  activeMonth: number;
  works: number;
  published: number;
  courses: number;
  assignments: number;
  submitted: number;
  reviewed: number;
  completionRate: number;
};

export type AdminLearningAnalytics = {
  generatedAt: string;
  organizations: number;
  students: number;
  teachers: number;
  activeWeek: number;
  activeMonth: number;
  works: number;
  published: number;
  courses: number;
  assignments: number;
  submitted: number;
  reviewed: number;
  completionRate: number;
  rows: AdminLearningOrgRow[];
};

export type Consultation = {
  id: string;
  school: string;
  contact: string;
  phone: string;
  needs: string;
  status: string;
  createdAt: string;
};
