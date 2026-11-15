export type OrgAdmin = {
  id: string;
  organizationId: string;
  username: string;
  displayName: string;
  role: string;
  status: string;
  lastLoginAt?: string;
  createdAt: string;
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
  minorPolicy?: {
    allowSelfPublish: boolean;
    allowVoiceClone: boolean;
    allowUpload: boolean;
    dailyGenerationLimit: number;
  };
  createdAt: string;
  updatedAt: string;
};

export type OrgSession = {
  accessToken: string;
  refreshToken?: string;
  expiresAt: string;
  admin: OrgAdmin;
  organization: Organization;
};

export type OrgProfile = {
  admin: OrgAdmin;
  organization: Organization;
  permissions: string[];
};

export type OrgOperation = {
  requestKey: string;
  organizationId: string;
  actorId: string;
  kind: string;
  resourceId: string;
  userId?: string;
  points?: number;
  status: 'succeeded';
  createdAt: string;
};

export type User = {
  id: string;
  phone: string;
  nickname: string;
  role: string;
  status: string;
  organizationId?: string;
  createdAt: string;
  updatedAt: string;
  lastLoginAt?: string;
};

export type OrgMember = {
  id: string;
  organizationId: string;
  userId: string;
  role: string;
  status: string;
  classIds?: string[];
  title?: string;
  guardianName?: string;
  guardianPhone?: string;
  guardianRelation?: string;
  createdAt: string;
};

export type MemberView = {
  member: OrgMember;
  user: User;
};

export type ClassGroup = {
  id: string;
  organizationId: string;
  name: string;
  grade: string;
  teacherId: string;
  teacherName: string;
  studentCount: number;
  courseIds: string[];
  createdAt: string;
};

export type Course = {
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
  createdAt: string;
  status?: string;
  updatedAt?: string;
  lessons?: Array<{ id: string; title: string; summary: string; durationMinutes: number; content: string; videoUrl?: string; sort: number }>;
};

export type OrgTemplate = {
  id: string;
  organizationId: string;
  title: string;
  type: "lesson-plan" | "activity" | "worksheet" | "rubric";
  grade: string;
  subject: string;
  summary: string;
  content: string;
  tags: string[];
  status: "draft" | "published" | "archived";
  usageCount: number;
  createdBy: string;
  createdAt: string;
  updatedAt: string;
};

export type OrgExhibition = {
  id: string;
  organizationId: string;
  title: string;
  description: string;
  coverUrl: string;
  workIds: string[];
  startAt: string;
  endAt: string;
  status: "draft" | "published" | "archived";
  sort: number;
  createdBy: string;
  createdAt: string;
  updatedAt: string;
};

export type Assignment = {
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

export type Work = {
  id: string;
  ownerId: string;
  ownerName: string;
  type: string;
  title: string;
  coverUrl: string;
  style: string;
  ratio: string;
  ageRange: string;
  status: string;
  pageCount: number;
  likeCount: number;
  viewCount: number;
  updatedAt: string;
};

export type Asset = {
  id: string;
  ownerId: string;
  ownerName?: string;
  organizationId?: string;
  name: string;
  url: string;
  thumbUrl?: string;
  mimeType: string;
  size: number;
  kind: string;
  width?: number;
  height?: number;
  status: string;
  createdAt: string;
};

export type StudentProgress = {
  userId: string;
  name: string;
  classId: string;
  activeDays: number;
  workCount: number;
  completedLessons: number;
  totalLessons: number;
  submittedAssignments: number;
  reviewedAssignments: number;
  lastActive: string;
};

export type ClassActivity = { classId:string; userId:string; name:string; studentCount:number; activeWeek:number; activeDays:number; workCount:number; completedLessons:number; totalLessons:number; submittedAssignments:number; reviewedAssignments:number; lastActive:string };

export type OrgDashboard = {
  organization: Organization;
  scope:'organization'|'classes';
  generatedAt:string;
  teacherCount: number;
  studentCount: number;
  classCount: number;
  courseCount: number;
  workCount: number;
  published: number;
  activeToday: number;
  activeWeek: number;
  activeMonth: number;
  completionRate: number;
  learningStudents:number;
  pointsQuota: number;
  pointsUsed: number;
  recentWorks: Work[];
  classActivity: ClassActivity[];
};

export type QuotaData = {
  organizationId: string;
  scope: "organization" | "teacher";
  storageQuotaMb: number;
  quotaPoints: number;
  usedPoints: number;
  remaining: number;
  allocations: Array<{
    userId: string;
    name: string;
    role: string;
    balance: number;
    lifetime: number;
  }>;
};

export type AuditLog = {
  id: string;
  organizationId?: string;
  actorId: string;
  actorName: string;
  actorType: string;
  action: string;
  resourceType: string;
  resourceId: string;
  summary: string;
  createdAt: string;
};
