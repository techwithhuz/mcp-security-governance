export type Severity = 'Critical' | 'High' | 'Medium' | 'Low';
export type TargetKind = 'skill' | 'agent' | 'mcp';
export type Status = 'pass' | 'warning' | 'fail';

export interface PatternSet {
  /** Keywords per check ID (SKL-SEC-001 … SKL-SEC-012, except 005/006). */
  keywords: Record<string, string[]>;
  /** Out-of-scope keywords per skill category (SKL-SEC-005). */
  scopeCreep: Record<string, string[]>;
  /** Required guardrail phrases per skill category (SKL-SEC-006). */
  safetyGuardrails: Record<string, string[]>;
  /** Fields SKILL.md frontmatter must declare (SKL-SEC-013). */
  requiredFrontmatterFields: string[];
}

export interface ScanOptions {
  /** Only scan this sub-folder of the repository. */
  folder?: string;
  /** Token for cloning private repositories (GitHub/GitLab PAT). */
  token?: string;
  /** Skill category for scope-creep and category guardrail rules (e.g. "data", "infra"). */
  category?: string;
  /** Override the bundled keyword lists. */
  patterns?: PatternSet;
  /** Load keyword lists from a ConfigMap-style directory (one file per key). */
  patternsDir?: string;
}

export interface Finding {
  checkID: string;
  severity: Severity;
  category: string;
  title: string;
  remediation: string;
  filePath?: string;
  line?: number;
  matchedPattern?: string;
}

export interface CheckResult {
  id: string;
  name: string;
  severity: Severity;
  passed: boolean;
  findingCount: number;
  remediation: string;
}

export interface TargetResult {
  kind: TargetKind;
  /** Skill folder, or the agent / MCP config file path, relative to the repository root. */
  path: string;
  files: string[];
  score: number;
  status: Status;
  checks: CheckResult[];
  findings: Finding[];
}

export interface ScanResult {
  tool: 'mcpg';
  version: string;
  target: string;
  folder?: string;
  /** Mean of the target scores, 0–100 (100 when nothing was found to scan). */
  score: number;
  status: Status;
  summary: {
    targets: number;
    filesScanned: number;
    findings: number;
    bySeverity: Record<Severity, number>;
    byKind: Record<TargetKind, number>;
  };
  results: TargetResult[];
}

export interface CheckDef {
  id: string;
  name: string;
  severity: Severity;
  category: string;
  remediation: string;
  weight?: number;
}

/** Scan a local directory, a git URL, or a GitHub "owner/repo" shorthand. */
export function scan(target: string, options?: ScanOptions): Promise<ScanResult>;
/** Scan a directory already on disk. */
export function scanDirectory(root: string, options?: ScanOptions): ScanResult;
/** Which kind of governed file a repository-relative path is, or '' if ignored. */
export function classify(relPath: string): TargetKind | '';
export function checks(kind: TargetKind): CheckDef[];
export function statusForScore(score: number): Status;
export function defaultPatterns(): PatternSet;
export function loadPatternsDir(dir: string): PatternSet;
export function createPatternSet(raw: Record<string, string[]>): PatternSet;
export function formatText(result: ScanResult, options?: { color?: boolean }): string;
export function resolveRemote(target: string): string;
export const VERSION: string;
