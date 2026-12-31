import type { Book, BookDocument, Character, Shot } from "@starpage/document-schema";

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
  consecutiveCheckinDays: number;
  preferredContentLanguage: string;
  exportWatermark?: string;
  agreementVersion?: string;
  agreementAcceptedAt?: string;
};

export type PointAccount = {
  userId: string;
  balance: number;
  held: number;
  lifetimeEarned: number;
  lifetimeSpent: number;
  expiringSoon: number;
  updatedAt: string;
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

export type Work = {
  id: string;
  ownerId: string;
  ownerName: string;
  type: "book" | "video" | "image" | "card" | "audio";
  title: string;
  subtitle?: string;
  coverUrl: string;
  style: string;
  ratio: string;
  language: string;
  ageRange: string;
  tags: string[] | null;
  status: string;
  seriesId?: string;
  pageCount: number;
  likeCount: number;
  favoriteCount: number;
  viewCount: number;
  createdAt: string;
  updatedAt: string;
  publishedAt?: string;
};

export type Series = {
  id: string;
  ownerId: string;
  title: string;
  description: string;
  coverUrl: string;
  tags: string[];
  status: string;
  workCount: number;
  workOrder?: string[];
  createdAt: string;
  updatedAt: string;
};

export type WorkList = {
  items: Work[];
  total: number;
  page: number;
  pageSize: number;
  series: Series[];
};

export type AssignmentSubmission = {
  id: string;
  assignmentId: string;
  organizationId: string;
  classId: string;
  studentId: string;
  studentName: string;
  workId?: string;
  content: string;
  status: string;
  score?: number;
  feedback?: string;
  submittedAt: string;
  reviewedAt?: string;
  reviewedBy?: string;
};

export type StudentAssignment = {
  id: string;
  organizationId: string;
  classId: string;
  courseId: string;
  title: string;
  description: string;
  dueAt: string;
  status: string;
  submittedCount: number;
  totalCount: number;
  createdAt: string;
};

export type StudentAssignmentView = {
  assignment: StudentAssignment;
  submission?: AssignmentSubmission;
  className: string;
  courseTitle?: string;
};

export type LearningCourse = {
  id: string; schoolId?: string; title: string; summary: string; coverUrl: string;
  grade: string; category: string; lessonCount: number; durationMinutes: number; teacherName: string;
  lessons?: Array<{ id: string; title: string; summary: string; content: string; videoUrl?: string; durationMinutes: number; sort: number }>;
};

export type CourseLearningProgress = {
  courseId: string; completedLessonIds: string[]; completedLessons: number;
  totalLessons: number; progressPercent: number; updatedAt: string;
};

export type StudentCourseView = {
  course: LearningCourse; progress: CourseLearningProgress; assigned: boolean; classNames: string[];
};

export type WorkDetail = {
  work: Work;
  book?: Book;
  video?: VideoProject;
  cardSet?: CardProject;
  document?: BookDocument;
  series?: Series;
};

export type CardTheme = {
  id: string;
  name: string;
  faction: string;
  description: string;
  coverUrl: string;
  color: string;
  tags: string[];
  prompt: string;
};

export type CardItem = {
  id: string;
  setId: string;
  ownerId: string;
  index: number;
  type: "role" | "item" | "scene";
  name: string;
  title: string;
  rarity: "SSR" | "SR" | "R";
  role: string;
  cost: number;
  attack: number;
  health: number;
  element: string;
  skillName: string;
  skillDescription: string;
  backstory: string;
  imageUrl: string;
  backColor: string;
  backText: string;
  status: string;
  createdAt: string;
  updatedAt: string;
};

export type CardSet = {
  id: string;
  workId: string;
  ownerId: string;
  themeId: string;
  name: string;
  description: string;
  mode: string;
  cardCount: number;
  step: number;
  createdAt: string;
  updatedAt: string;
};

export type CardProject = {
  set: CardSet;
  theme: CardTheme;
  cards: CardItem[];
};

export type VideoShot = {
  id: string;
  index: number;
  title: string;
  narration: string;
  visual: string;
  prompt: string;
  imageUrl: string;
  clipUrl?: string;
  duration: number;
  transition: string;
  transitionDuration: number;
  subtitle: string;
  status: string;
};

export type VideoProject = {
  workId: string;
  ownerId: string;
  step: number;
  theme: string;
  genre: string;
  script: string;
  summary: string;
  moral: string;
  style: string;
  ratio: string;
  duration: number;
  voice: string;
  musicId?: string;
  musicTitle?: string;
  subtitleStyle: string;
  subtitleFontSize: number;
  subtitlePosition: string;
  coverTitle: string;
  coverSubtitle: string;
  coverUrl: string;
  agreementVersion?: string;
  agreementAcceptedAt?: string;
  shots: VideoShot[];
  createdAt: string;
  updatedAt: string;
};

export type VideoExportOptions = {
  server: boolean;
  audio: { id: string; name: string }[];
};

export type VideoExportTicket = {
  ticketId: string;
  allowed: boolean;
  format: string;
  width: number;
  height: number;
  watermark: boolean;
  remaining: number;
  expiresAt: string;
  project: VideoProject;
  shots: {
    id: string;
    imageUrl: string;
    narration: string;
    subtitle: string;
    duration: number;
    transition: string;
    transitionDuration: number;
  }[];
};

export type AuthSession = {
  accessToken: string;
  refreshToken: string;
  expiresAt: string;
  user: User;
  account: PointAccount;
  subscription?: Subscription;
  plan?: Plan;
  organization?: {
    id: string;
    name: string;
    code: string;
  };
};

export type ProfileResponse = {
  user: User;
  account: PointAccount;
  subscription?: Subscription;
  plan?: Plan;
  stats: Record<string, number>;
};

export type JobStatus = "queued" | "running" | "succeeded" | "failed" | "canceled";

export type Job = {
	requestId?: string;
	requestKey?: string;
  retryOf?: string;
  id: string;
  ownerId: string;
  workId?: string;
  capability: string;
  provider: string;
  model: string;
  status: JobStatus;
  progress: number;
  stage: string;
  input: Record<string, unknown>;
  output?: Record<string, unknown>;
  cost: number;
  originalCost: number;
  discountPercent?: number;
  error?: string;
  deadLetter?: boolean;
  attempts: number;
  queueName: string;
  createdAt: string;
  startedAt?: string;
  completedAt?: string;
};

export type JobList = {
  items: Job[];
  total: number;
  page: number;
  pageSize: number;
};

export type JobEstimate = {
  capability: string;
  revision?: number;
  tool?: string;
  name: string;
  provider: string;
  model: string;
  unit: string;
  originalCost: number;
  cost: number;
  discountPercent: number;
  balance: number;
  held: number;
  sufficient: boolean;
  canRun: boolean;
  blockedReason?: string;
  localPreview?: boolean;
  queueName: string;
  estimatedSeconds: number;
};

export type Tool = {
  key: string;
  name: string;
  description: string;
  category: string;
  capability: string;
  points: number;
  memberPoints: number;
  ratio?: string;
  accent: string;
  inputs: string[];
  enabled: boolean;
  runMode?: "local-preview" | "unavailable";
};

export type PromptPreset = {
  id: string;
  ownerId?: string;
  name: string;
  description: string;
  prompt: string;
  official: boolean;
  toolKey?: string;
  lastUsedAt?: string;
  createdAt: string;
};

export type Voice = {
  id: string;
  name: string;
  description: string;
  gender: string;
  age: string;
  style: string;
  previewText: string;
  premium: boolean;
  personal?: boolean;
};

export type PersonalVoice = {
  id: string;
  name: string;
  jobId: string;
  agreementVersion: string;
  consentedAt: string;
  createdAt: string;
  available: boolean;
};

export type VoiceLibrary = {
  enabled: boolean;
  reason?: string;
  agreementVersion: string;
  agreementText: string;
  items: PersonalVoice[];
};

export type Music = {
  id: string;
  title: string;
  mood: string;
  durationSeconds: number;
  tags: string[];
  copyrightStatus: string;
  premium: boolean;
};

export type Style = {
  id: string;
  name: string;
  category: string;
  prompt: string;
  previewUrl: string;
  tags: string[];
};

export type LedgerEntry = {
  id: string;
  userId: string;
  type: string;
  amount: number;
  balanceAfter: number;
  heldAfter: number;
  scene: string;
  refId?: string;
  note?: string;
  expiresAt?: string;
  createdAt: string;
};

export type Order = {
  id: string;
  idempotencyKey?: string;
  userId: string;
  kind: string;
  productId: string;
  productName: string;
  amountCents: number;
  originalAmountCents?: number;
  discountCents?: number;
  couponCode?: string;
  points?: number;
  membership?: {
    schemaVersion: 1;
    monthlyPoints: number;
    period: string;
    level: number;
    startsAt?: string;
    expiresAt?: string;
    grantedMonths?: number;
    renewal?: boolean;
    priorPeriods?: Array<{
      planId: string;
      planName: string;
      level: number;
      startsAt: string;
      expiresAt: string;
      period?: string;
    }>;
  };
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
  orderId: string;
  title: string;
  taxNumber: string;
  email: string;
  amountCents: number;
  status: string;
  fileUrl?: string;
  createdAt: string;
  issuedAt?: string;
};

export type BillingOverview = {
  account: PointAccount;
  subscription?: Subscription;
  plan?: Plan;
  recentLedger: LedgerEntry[];
};

export type FreeQuota = {
  dailyPoints: number;
  grantedToday: number;
  remainingPoints: number;
  lastGrantedAt?: string;
  nextGrantAt: string;
  member: boolean;
  canClaim: boolean;
};

export type Notification = {
  id: string;
  kind: string;
  title: string;
  body: string;
  link?: string;
  read: boolean;
  createdAt: string;
};

export type BookCharacter = Character;
export type BookShot = Shot;

export type PublicationCard = {
  id: string;
  workId: string;
  title: string;
  summary: string;
  authorId: string;
  authorName: string;
  coverUrl: string;
  ratio: string;
  tags: string[];
  pageCount: number;
  likeCount: number;
  favoriteCount: number;
  viewCount: number;
  publishedAt: string;
};

export type LibraryCharacter = {
  id: string;
  ownerId: string;
  name: string;
  category: string;
  role: string;
  age: string;
  gender: string;
  appearance: string;
  style: string;
  prompt: string;
  imageUrl: string;
  refImageUrl?: string;
  actions?: string[];
  expressions?: string[];
  useCount: number;
  version: number;
  createdAt: string;
  updatedAt: string;
};

export type CharacterVersion = {
  id: string;
  characterId: string;
  version: number;
  label: string;
  snapshot: LibraryCharacter;
  createdAt: string;
};

export type Asset = {
  id: string;
  ownerId: string;
  name: string;
  url: string;
  thumbUrl?: string;
  mimeType: string;
  size: number;
  kind: string;
  width?: number;
  height?: number;
  status: string;
  favorited: boolean;
  createdAt: string;
};

export type Artifact = {
  id: string;
  jobId: string;
  name: string;
  mimeType: string;
  size: number;
  url: string;
  status: string;
  expiresAt: string;
  createdAt: string;
};

export type NotaryRecord = {
  id: string;
  certificateNo: string;
  workId: string;
  publicationId: string;
  ownerId: string;
  ownerName: string;
  title: string;
  kind: string;
  contentHash: string;
  hashAlgorithm: string;
  signature: string;
  signatureMethod: string;
  issuer: string;
  status: string;
  issuedAt: string;
  verificationUrl: string;
};

export type NotaryVerification = { valid: boolean; contentHashMatches: boolean; signatureValid: boolean; statusValid: boolean; snapshotAvailable: boolean; metadataMatches: boolean; publicationReadable: boolean; message: string; certificate: NotaryRecord };

export type PrintProduct = {
  id: string;
  name: string;
  description: string;
  binding: string;
  size: string;
  paper: string;
  cover: string;
  basePriceCents: number;
  perPageCents: number;
  minPages: number;
  maxPages: number;
  productionDays: number;
  enabled: boolean;
};

export type PrintAddress = {
  id: string;
  userId: string;
  recipient: string;
  phone: string;
  province: string;
  city: string;
  district: string;
  detail: string;
  postalCode?: string;
  isDefault: boolean;
  createdAt: string;
  updatedAt: string;
};

export type PrintQuote = {
  workId: string;
  productId: string;
  title: string;
  pageCount: number;
  copies: number;
  unitPriceCents: number;
  subtotalCents: number;
  shippingCents: number;
  totalCents: number;
  currency: string;
  estimatedShipAt: string;
  product: PrintProduct;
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
  addressId: string;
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
  updatedAt: string;
};
