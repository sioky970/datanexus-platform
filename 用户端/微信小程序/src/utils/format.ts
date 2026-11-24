/** 格式化 ISO 时间：输出 YYYY-MM-DD HH:mm，非法值原样返回 */
export function formatDateTime(input?: string): string {
  if (!input) return '—'
  const date = new Date(input)
  if (Number.isNaN(date.getTime())) return input
  const pad = (value: number) => (`0${value}`).slice(-2)
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(
    date.getMinutes(),
  )}`
}
