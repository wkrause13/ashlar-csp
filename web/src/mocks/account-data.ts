import type {
  Activity,
  ActivityType,
  Task,
  TaskStatus,
  TaskPriority,
  Ticket,
  TicketStatus,
  TicketSeverity,
  Contact,
  Product,
} from "@/api/types";

// Helper to generate random ID
const generateId = () => Math.random().toString(36).substring(2, 11);

// Helper to get random date within range
const randomDate = (daysAgo: number, daysFromNow = 0): string => {
  const start = new Date();
  start.setDate(start.getDate() - daysAgo);
  const end = new Date();
  end.setDate(end.getDate() + daysFromNow);
  const date = new Date(
    start.getTime() + Math.random() * (end.getTime() - start.getTime())
  );
  return date.toISOString();
};

// Helper to pick random item from array
const pick = <T>(arr: T[]): T => arr[Math.floor(Math.random() * arr.length)];

// ============================================
// Mock Activities
// ============================================

const activityTypes: ActivityType[] = [
  "call",
  "email",
  "meeting",
  "note",
  "slack",
  "ticket",
  "deploy",
  "gmail_email",
  "gong_call",
  "zendesk_comment",
  "calendar_event",
  "activity_log",
];

const activityTitles: Record<ActivityType, string[]> = {
  call: [
    "Discovery call with engineering team",
    "Follow-up call with CTO",
    "Quarterly business review",
    "Technical deep dive",
    "Support escalation call",
  ],
  email: [
    "Sent product roadmap update",
    "Shared pricing proposal",
    "Follow-up on implementation",
    "Weekly status update",
    "Contract renewal discussion",
  ],
  meeting: [
    "Executive business review",
    "Architecture review session",
    "Product demo",
    "Onboarding kickoff",
    "Quarterly planning",
  ],
  note: [
    "Internal sync notes",
    "Customer feedback summary",
    "Risk assessment update",
    "Success plan review",
    "Stakeholder mapping update",
  ],
  slack: [
    "Quick question about API limits",
    "Shared documentation link",
    "Deployment assistance",
    "Bug report discussion",
    "Feature request follow-up",
  ],
  ticket: [
    "Support ticket opened",
    "Escalation resolved",
    "Feature request submitted",
    "Bug report filed",
    "Documentation request",
  ],
  deploy: [
    "Production deployment v2.1.0",
    "Staging environment update",
    "Hotfix deployment",
    "New feature rollout",
    "Configuration change",
  ],
  // Backend source types
  gmail_email: [
    "Gmail: Product inquiry",
    "Gmail: Technical support request",
    "Gmail: Follow-up email",
    "Gmail: Contract discussion",
    "Gmail: Meeting recap",
  ],
  gong_call: [
    "Gong: Sales call recording",
    "Gong: Technical review call",
    "Gong: Customer feedback session",
    "Gong: Quarterly review",
    "Gong: Demo walkthrough",
  ],
  zendesk_comment: [
    "Zendesk: Support ticket update",
    "Zendesk: Customer reply",
    "Zendesk: Agent note added",
    "Zendesk: Resolution comment",
    "Zendesk: Follow-up message",
  ],
  calendar_event: [
    "Calendar: Quarterly Business Review",
    "Calendar: Technical sync",
    "Calendar: Product demo",
    "Calendar: Onboarding session",
    "Calendar: Team standup",
  ],
  activity_log: [
    "Activity Log: Customer meeting notes",
    "Activity Log: Call summary",
    "Activity Log: Email follow-up",
    "Activity Log: Implementation update",
    "Activity Log: Success plan review",
  ],
  zendesk_ticket: [
    "Zendesk: New support ticket",
    "Zendesk: Priority issue opened",
    "Zendesk: Feature request ticket",
    "Zendesk: Bug report submitted",
    "Zendesk: Urgent escalation",
  ],
  github_issue: [
    "GitHub: Bug fix request",
    "GitHub: Feature enhancement",
    "GitHub: Documentation update needed",
    "GitHub: Performance issue",
    "GitHub: Security patch required",
  ],
};

const userNames = [
  "Sarah Johnson",
  "Mike Chen",
  "Emily Davis",
  "Alex Thompson",
  "Jordan Lee",
];

const contactNames = [
  "John Smith",
  "Lisa Wang",
  "David Brown",
  "Maria Garcia",
  "James Wilson",
];

export function generateMockActivities(_companyId: string, count = 20): Activity[] {
  return Array.from({ length: count }, () => {
    const type = pick(activityTypes);
    const timestamp = randomDate(30);
    return {
      id: generateId(),
      type,
      title: pick(activityTitles[type]),
      description:
        Math.random() > 0.3
          ? "Additional context and notes about this activity."
          : null,
      timestamp,
      occurredAt: timestamp,
      lastActivityAt: timestamp,
      contactId: Math.random() > 0.4 ? generateId() : null,
      contactName: Math.random() > 0.4 ? pick(contactNames) : null,
      userId: generateId(),
      userName: pick(userNames),
      metadata: {},
      pinned: Math.random() > 0.9,
    };
  }).sort(
    (a, b) => new Date(b.timestamp).getTime() - new Date(a.timestamp).getTime()
  );
}

// ============================================
// Mock Tasks
// ============================================

const taskTitles = [
  "Schedule QBR meeting",
  "Review success plan",
  "Follow up on expansion opportunity",
  "Complete security questionnaire",
  "Send contract renewal proposal",
  "Prepare executive summary",
  "Document architecture decisions",
  "Update stakeholder map",
  "Coordinate product training",
  "Review support tickets",
];

const taskStatuses: TaskStatus[] = [
  "",
  "in_progress",
  "blocked",
  "complete",
];
const taskPriorities: TaskPriority[] = ["low", "medium", "high"];

export function generateMockTasks(companyId: string, count = 8): Task[] {
  const now = new Date();
  return Array.from({ length: count }, () => {
    const status = pick(taskStatuses);
    const daysOffset = Math.floor(Math.random() * 30) - 10;
    const dueDate = new Date(now);
    dueDate.setDate(dueDate.getDate() + daysOffset);

    return {
      id: generateId(),
      title: pick(taskTitles),
      description:
        Math.random() > 0.5
          ? "Additional details and context for this task."
          : null,
      dueDate: dueDate.toISOString(),
      status,
      priority: pick(taskPriorities),
      assigneeId: generateId(),
      assigneeName: pick(userNames),
      externalAssignee: Math.random() > 0.8 ? pick(["John Smith", "Jane Doe", "Mike Johnson"]) : null,
      companyId,
      contactId: Math.random() > 0.6 ? generateId() : null,
      goalId: null,
      createdAt: randomDate(60),
      updatedAt: randomDate(7),
    };
  }).sort((a, b) => {
    if (a.status === "complete" && b.status !== "complete") return 1;
    if (a.status !== "complete" && b.status === "complete") return -1;
    return (
      new Date(a.dueDate!).getTime() - new Date(b.dueDate!).getTime()
    );
  });
}

// ============================================
// Mock Tickets
// ============================================

const ticketSubjects = [
  "API rate limiting issues",
  "Authentication errors in production",
  "Dashboard loading slowly",
  "Feature request: bulk export",
  "Integration sync failing",
  "Permission denied errors",
  "Data discrepancy in reports",
  "SSL certificate expiring",
];

const ticketStatuses: TicketStatus[] = [
  "open",
  "in_progress",
  "waiting",
  "resolved",
  "closed",
];
const ticketSeverities: TicketSeverity[] = ["low", "medium", "high", "critical"];

export function generateMockTickets(companyId: string, count = 5): Ticket[] {
  return Array.from({ length: count }, () => {
    const status = pick(ticketStatuses);
    const createdAt = randomDate(60);
    return {
      id: generateId(),
      subject: pick(ticketSubjects),
      description: "Detailed description of the issue and steps to reproduce.",
      status,
      severity: pick(ticketSeverities),
      companyId,
      contactId: generateId(),
      contactName: pick(contactNames),
      assigneeId: Math.random() > 0.2 ? generateId() : null,
      assigneeName: Math.random() > 0.2 ? pick(userNames) : null,
      createdAt,
      updatedAt: randomDate(7),
      resolvedAt:
        status === "resolved" || status === "closed" ? randomDate(3) : null,
    };
  }).sort(
    (a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime()
  );
}

// ============================================
// Mock Contacts
// ============================================

const titles = [
  "CTO",
  "VP of Engineering",
  "Director of Platform",
  "Engineering Manager",
  "DevOps Lead",
  "Principal Architect",
  "Head of Infrastructure",
  "Product Manager",
];

const roles = [
  "Decision Maker",
  "Technical Champion",
  "End User",
  "Executive Sponsor",
  "Influencer",
  "Evaluator",
];

export function generateMockContacts(companyId: string, companyName: string, count = 6): Contact[] {
  return Array.from({ length: count }, (_, i) => ({
    id: generateId(),
    sourceId: `003${generateId()}`,
    firstName: pick(["John", "Sarah", "Mike", "Emily", "David", "Lisa"]),
    lastName: pick(["Smith", "Johnson", "Williams", "Brown", "Jones", "Garcia"]),
    email: `contact${i + 1}@${companyName?.toLowerCase().replace(/\s+/g, "") || "company"}.com`,
    title: pick(titles),
    phone: Math.random() > 0.4 ? "+1 (555) 123-4567" : null,
    companyId,
    companyName,
    role: pick(roles),
    isPrimary: i === 0,
    createdAt: randomDate(365),
    updatedAt: randomDate(30),
  }));
}

// ============================================
// Mock Products
// ============================================

const productNames = [
  "Gloo Gateway",
  "Gloo Mesh",
  "Gloo Platform",
  "Gloo Edge",
  "Ambient Mesh",
];

const environments = ["Production", "Staging", "Development", "QA"];
const versions = ["2.5.0", "2.4.3", "2.3.1", "2.2.0", "2.1.5"];

export function generateMockProducts(companyId: string, count = 3): Product[] {
  const usedNames = new Set<string>();
  return Array.from({ length: count }, () => {
    let name = pick(productNames);
    while (usedNames.has(name) && usedNames.size < productNames.length) {
      name = pick(productNames);
    }
    usedNames.add(name);

    const status = pick(["trial", "active", "active", "active", "expired"] as const);
    return {
      id: generateId(),
      name,
      status,
      companyId,
      environment: pick(environments),
      version: pick(versions),
      deployedAt: randomDate(180),
      expiresAt: status === "trial" ? randomDate(-30, 60) : null,
      createdAt: randomDate(365),
      updatedAt: randomDate(30),
    };
  });
}
