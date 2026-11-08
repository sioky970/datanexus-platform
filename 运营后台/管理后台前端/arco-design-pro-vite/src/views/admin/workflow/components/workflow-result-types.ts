export interface WorkflowResultSummaryCard {
  key: string;
  label: string;
  value: string;
  hint?: string;
  span?: number;
}

export interface WorkflowResultChartPanel {
  key: string;
  title: string;
  description?: string;
  type?: string;
  option: Record<string, unknown>;
  span?: number;
  height?: string;
}
