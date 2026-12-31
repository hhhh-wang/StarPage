export type PublicationCard = {
  id: string;
  type: string;
  workId: string;
  title: string;
  summary: string;
  authorId: string;
  authorName: string;
  coverUrl: string;
  ratio: string;
  tags: string[];
  seriesId?: string;
  style: string;
  pageCount: number;
  likeCount: number;
  favoriteCount: number;
  viewCount: number;
  aigcLabel?: string;
  publishedAt: string;
  liked?: boolean;
  favorited?: boolean;
};

export type PublicationList = {
  items: PublicationCard[]; total: number; page: number; pageSize: number;
  topics: Array<{ name: string; count: number }>;
  series: Array<{ id: string; title: string; description: string; coverUrl: string; workCount: number }>;
};

export type CanvasObject = {
  id: string;
  type: string;
  x: number;
  y: number;
  width: number;
  height: number;
  rotation: number;
  zIndex: number;
  visible: boolean;
  locked: boolean;
  name: string;
  props: Record<string, unknown>;
};

export type BookPage = {
  id: string;
  index: number;
  kind: string;
  ratio: string;
  background: string;
  backgroundColor: string;
  narration: string;
  audioUrl?: string;
  audioVoiceId?: string;
  audioStatus?: string;
  musicId?: string;
  objects: CanvasObject[];
};

export type PublicationDetail = {
  publication: {
    id: string;
    workId: string;
    kind?: string;
    title: string;
    summary: string;
    authorId: string;
    authorName: string;
    coverUrl: string;
    ratio: string;
    tags: string[];
    seriesId?: string;
    style: string;
    ageRange: string;
    duration?: number;
    pages: BookPage[];
    likeCount: number;
    favoriteCount: number;
    viewCount: number;
    aigcLabel?: string;
    publishedAt?: string;
    createdAt: string;
  };
  series?: { id: string; title: string; description: string; coverUrl: string };
  liked: boolean;
  favorited: boolean;
  comments: Array<{ id: string; userId?: string; userName: string; content: string; createdAt: string; userAvatar?: string; status?: string }>;
  authorWorks: number;
  authorOrganization?: { name: string; brandColor: string };
};

export type NotaryVerification = {
  valid: boolean;
  statusValid: boolean;
  snapshotAvailable: boolean;
  metadataMatches: boolean;
  publicationReadable: boolean;
  contentHashMatches: boolean;
  signatureValid: boolean;
  message: string;
  certificate: {
    certificateNo: string;
    workId: string;
    publicationId: string;
    ownerName: string;
    title: string;
    kind: string;
    contentHash: string;
    hashAlgorithm: string;
    signatureMethod: string;
    issuer: string;
    status: string;
    issuedAt: string;
    verificationUrl: string;
  };
};

export type Article = {
  id: string;
  type: string;
  title: string;
  slug: string;
  summary: string;
  content: string;
  coverUrl: string;
  tags: string[];
  publishedAt: string;
  authorName?: string;
};

export type Notice = {
  id: string;
  title: string;
  body: string;
  level: string;
  link?: string;
  createdAt: string;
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
  name: string;
  school?: string;
  contact: string;
  phone: string;
  status: "pending" | "approved" | "rejected" | "waitlisted";
  note?: string;
  reviewNote?: string;
  createdAt: string;
};

export type ActivityJudgeScore = {
  judgeId: string;
  judgeName: string;
  score: number;
  comment?: string;
  createdAt: string;
};

export type ActivitySubmission = {
  id: string;
  activityId: string;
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

export type ActivityLeaderboardEntry = {
  rank: number;
  submissionId: string;
  publicationId: string;
  userName: string;
  title: string;
  coverUrl: string;
  averageScore: number;
  judgeCount: number;
};

export type ActivityCompetitionView = {
  activity: Activity;
  submission?: ActivitySubmission;
  leaderboard: ActivityLeaderboardEntry[];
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
  pendingPlanId?: string;
  pendingPlanName?: string;
  pendingStartsAt?: string;
};

export type MembershipOrder = {
  id: string; userId: string; kind: string; productId: string; productName: string;
  amountCents: number; originalAmountCents?: number; discountCents?: number; couponCode?: string;
  idempotencyKey?: string; status: string; paymentMethod: string; createdAt: string;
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

export type Course = {
  id: string;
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
  lessons?: Array<{ id: string; title: string; summary: string; durationMinutes: number; content: string; videoUrl?: string; sort: number }>;
};

export type CourseLearningProgress = {
  courseId: string;
  completedLessonIds: string[];
  totalLessons: number;
  completedLessons: number;
  progressPercent: number;
  updatedAt: string;
};

export type ReadingProgress = {
  userId: string;
  publicationId: string;
  pageId: string;
  pageIndex: number;
  totalPages: number;
  progressPercent: number;
  updatedAt: string;
};
