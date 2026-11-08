/**
 * 有限并发执行工具（2026-10-22）
 *
 * 背景：分析方案由多个独立维度组成，每个维度都要单独请求大模型。串行执行会把
 * 总耗时累加成「维度数 × 单次生成耗时」；改为有限并发后总耗时接近「最慢的那次」。
 *
 * 约定：
 *  - 并发数固定由调用方指定（默认 3），避免一次性打满模型侧并发限制与 AI 额度校验；
 *  - 单个任务抛错不会中断其余任务（由 worker 内自行捕获），返回结果保持输入顺序；
 *  - 调用方通过 batchAbort 之类的标记在 worker 开头自行判断是否中止。
 */
export async function runWithConcurrency<T, R>(
  items: T[],
  limit: number,
  worker: (item: T, index: number) => Promise<R>,
): Promise<R[]> {
  const results: R[] = new Array(items.length);
  if (items.length === 0) return results;
  const workerCount = Math.max(1, Math.min(limit, items.length));
  let cursor = 0;

  const runners = Array.from({ length: workerCount }, async () => {
    while (true) {
      const index = cursor;
      cursor += 1;
      if (index >= items.length) return;
      results[index] = await worker(items[index], index);
    }
  });

  await Promise.all(runners);
  return results;
}
