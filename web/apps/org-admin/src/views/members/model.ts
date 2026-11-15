import type { ClassGroup, MemberView } from "../../types";

export type MemberRecord = MemberView & { member: MemberView["member"] & { title?: string } };
export type GuardianInput = { guardianName: string; guardianPhone: string; guardianRelation: string };
export type MemberInput = GuardianInput & {
  role: "student" | "teacher";
  name: string;
  phone: string;
  password: string;
  title: string;
  classIds: string[];
};
export type MemberExpectation = Omit<MemberInput, "password">;
export type ImportRow = { line: number; cells: string[]; input: MemberInput };

export const importHeader = "姓名,手机号,角色,班级名称";

export function createRequestKey() {
  if (typeof crypto.randomUUID === "function") return crypto.randomUUID();
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  bytes[6] = (bytes[6]! & 15) | 64; bytes[8] = (bytes[8]! & 63) | 128;
  const hex = [...bytes].map(value => value.toString(16).padStart(2, "0")).join("");
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}

export function validatePassword(password: string) {
  const length = new TextEncoder().encode(password).length;
  if ([...password].length < 8 || length > 72) throw new Error("初始密码至少需要 8 个字符，且不超过 72 字节，请填写后再提交。");
}

export function guardianInput(value: GuardianInput, optional = false): GuardianInput {
  const input = {
    guardianName: value.guardianName.trim(),
    guardianPhone: value.guardianPhone.trim(),
    guardianRelation: value.guardianRelation.trim() || "parent",
  };
  if ((!optional || input.guardianName || input.guardianPhone) && (!input.guardianName || !/^1\d{10}$/.test(input.guardianPhone))) {
    throw new Error("请同时填写家长姓名和有效的 11 位手机号。");
  }
  if ([...input.guardianName].length > 30 || !["parent", "guardian", "teacher"].includes(input.guardianRelation)) {
    throw new Error("家长姓名最多 30 个字，请选择有效的监护关系。");
  }
  return input;
}

export function memberInput(value: MemberInput, classes: ClassGroup[]): MemberInput {
  const input = {
    ...value,
    name: value.name.trim(),
    phone: value.phone.trim(),
    title: value.title.trim(),
    classIds: [...new Set(value.classIds)],
    ...(value.role === "student" ? guardianInput(value, true) : { guardianName: "", guardianPhone: "", guardianRelation: "" }),
  };
  if (!["student", "teacher"].includes(input.role)) throw new Error("成员角色必须是学生或教师。");
  if (!input.name || [...input.name].length > 30 || !/^1\d{10}$/.test(input.phone)) {
    throw new Error("请填写 1–30 字的姓名和有效的 11 位手机号。");
  }
  if ([...input.title].length > 40) throw new Error("教师职务最多 40 个字。");
  if (input.classIds.length > 100) throw new Error("每位成员最多加入 100 个班级。");
  if (input.classIds.some(id => !classes.some(item => item.id === id))) {
    throw new Error("所选班级已不可用，请重新读取班级目录后核对。");
  }
  validatePassword(input.password);
  if (input.role === "student") input.title = "";
  return input;
}

export function withoutPassword(input: MemberInput): MemberExpectation {
  const { password: _password, ...value } = input;
  return { ...value, classIds: [...value.classIds] };
}

export function readMembers(value: unknown, organizationId: string, teacherOnly = false): MemberRecord[] {
  if (!Array.isArray(value)) throw new Error("成员响应不完整，请重新读取。");
  const ids = new Set<string>();
  for (const row of value as MemberRecord[]) {
    if (!row?.member?.id || !row.user?.id || row.member.userId !== row.user.id || row.member.organizationId !== organizationId ||
      row.user.organizationId && row.user.organizationId !== organizationId ||
      !["teacher", "student"].includes(row.member.role) || teacherOnly && row.member.role !== "student" ||
      !["active", "disabled"].includes(row.member.status) || typeof row.user.nickname !== "string" || typeof row.user.phone !== "string" ||
      row.member.classIds !== undefined && (!Array.isArray(row.member.classIds) || row.member.classIds.some(id => typeof id !== "string")) || ids.has(row.member.id)) {
      throw new Error("成员资料与当前机构身份或可访问范围不一致，请重新登录核对。");
    }
    ids.add(row.member.id);
  }
  return (value as MemberRecord[]).map(row => ({ member: { ...row.member, classIds: [...(row.member.classIds || [])] }, user: { ...row.user } }));
}

export function readClasses(value: unknown, organizationId: string): ClassGroup[] {
  if (!Array.isArray(value) || value.some(item => !item?.id || item.organizationId !== organizationId || typeof item.name !== "string") ||
    new Set(value.map(item => item.id)).size !== value.length) {
    throw new Error("班级目录与当前机构身份不一致，请重新读取。");
  }
  return value.map(item => ({ ...item, courseIds: [...(item.courseIds || [])] })) as ClassGroup[];
}

export function sameGuardian(record: MemberRecord, input: GuardianInput) {
  return (record.member.guardianName || "") === input.guardianName && (record.member.guardianPhone || "") === input.guardianPhone &&
    (record.member.guardianRelation || "parent") === input.guardianRelation;
}

export function matchesExpectation(record: MemberRecord, input: MemberExpectation) {
  return record.user.phone === input.phone && record.user.nickname === input.name && record.member.role === input.role &&
    [...(record.member.classIds || [])].sort().join("\n") === [...input.classIds].sort().join("\n") &&
    (!input.title || (record.member.title || "") === input.title) &&
    (!(input.guardianName || input.guardianPhone) || sameGuardian(record, input));
}

// Excel 粘贴与 CSV 引号都在解析时处理，避免逗号姓名、未知角色或班级被静默改写。
function delimitedRows(text: string) {
  const source = text.replace(/^\uFEFF/, "");
  const delimiter = source.split(/\r?\n/, 1)[0]?.includes("\t") ? "\t" : ",";
  const rows: Array<{ line: number; cells: string[] }> = [];
  let cells: string[] = [], cell = "", quoted = false, endedQuote = false, line = 1, start = 1;
  function finishCell() { cells.push(cell.trim()); cell = ""; endedQuote = false; }
  function finishRow() { finishCell(); if (cells.some(Boolean)) rows.push({ line: start, cells }); cells = []; }
  for (let index = 0; index < source.length; index++) {
    const character = source[index];
    if (quoted) {
      if (character === '"') {
        if (source[index + 1] === '"') { cell += '"'; index++; }
        else { quoted = false; endedQuote = true; }
      } else { cell += character; if (character === "\n") line++; }
    } else if (character === '"') {
      if (cell.trim() || endedQuote) throw new Error(`第 ${line} 行的引号位置不正确。`);
      quoted = true;
    } else if (character === delimiter) finishCell();
    else if (character === "\n" || character === "\r") {
      if (character === "\r" && source[index + 1] === "\n") index++;
      finishRow(); line++; start = line;
    } else {
      if (endedQuote && character.trim()) throw new Error(`第 ${line} 行的引号后需要分隔符。`);
      cell += character;
    }
  }
  if (quoted) throw new Error(`第 ${start} 行的引号没有闭合。`);
  finishRow();
  return rows;
}

export function parseMembersCSV(text: string, classes: ClassGroup[], password: string) {
  const rows: ImportRow[] = [], errors: string[] = [];
  let parsed: ReturnType<typeof delimitedRows>;
  try { parsed = delimitedRows(text); } catch (failure) { return { rows, errors: [(failure as Error).message] }; }
  if (!parsed.length) return { rows, errors: ["请粘贴表头和至少一行成员数据。"] };
  const header = parsed.shift()!.cells;
  if (header.length < 3 || header.length > 4 || header[0] !== "姓名" || header[1] !== "手机号" || header[2] !== "角色") {
    return { rows, errors: ["表头需要按顺序包含：姓名、手机号、角色、班级名称（可选）。"] };
  }
  if (parsed.length > 100) return { rows, errors: ["每次最多导入 100 行，请分批导入成员。"] };
  const phones = new Map<string, number>();
  for (const row of parsed) {
    try {
      if (row.cells.length < 3 || row.cells.length > 4) throw new Error("需要 3–4 列，请检查分隔符与引号。");
      const [name = "", phone = "", role = "", classNames = ""] = row.cells;
      if (phones.has(phone)) throw new Error(`手机号与第 ${phones.get(phone)} 行重复。`);
      phones.set(phone, row.line);
      const classIds = classNames.split(/[、/]/).map(name => name.trim()).filter(Boolean).map(name => {
        const exactId = classes.find(item => item.id === name);
        if (exactId) return exactId.id;
        const matches = classes.filter(item => item.name === name);
        if (matches.length !== 1) throw new Error(matches.length ? `班级“${name}”有重名，请使用班级 ID。` : `找不到当前机构的班级“${name}”。`);
        return matches[0]!.id;
      });
      if (role !== "teacher" && role !== "student") throw new Error("角色需要填写 student 或 teacher。");
      const input = memberInput({ name, phone, role, password, classIds, title: "", guardianName: "", guardianPhone: "", guardianRelation: "parent" }, classes);
      rows.push({ ...row, input });
    } catch (failure) { errors.push(`第 ${row.line} 行：${(failure as Error).message}`); }
  }
  if (!parsed.length) errors.push("请粘贴至少一行成员数据。");
  return { rows, errors };
}

export function importRowsText(rows: ImportRow[]) {
  const quote = (cell: string) => /[",\r\n]/.test(cell) ? '"' + cell.replace(/"/g, '""') + '"' : cell;
  return [importHeader, ...rows.map(row => row.cells.map(quote).join(","))].join("\n");
}
