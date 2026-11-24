import { ScrollView, Text, View } from '@tarojs/components'
import { useRouter } from '@tarojs/taro'
import { useEffect, useState } from 'react'
import ChartCanvas from '../../components/chart-canvas'
import { loadVizViews, VizView } from '../../../services/viz'
import './index.scss'

/**
 * AI 回答的可视化详情页（分包 package-report）
 *
 * 数据来源：首页对话消息点「查看数据图表」时，viz 视图已按 id 落在本地存储。
 * 主包不引入任何图表依赖，Canvas 运行时只存在于本分包。
 */
export default function AssistantVizPage() {
  const router = useRouter()
  const [views, setViews] = useState<VizView[]>([])
  // 分包首次加载与 Canvas 初始化需要时间，先渲染骨架屏，避免用户以为点击没反应
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    const vizId = router.params?.vizId || ''
    const timer = setTimeout(() => {
      setViews(loadVizViews(vizId))
      setLoading(false)
    }, 60)
    return () => clearTimeout(timer)
  }, [])

  return (
    <View className="viz-page">
      <View className="viz-page__head">
        <Text className="viz-page__title">数据详情</Text>
        <Text className="viz-page__sub">数值取自你的店铺真实经营数据，缺失项不参与展示</Text>
      </View>

      {loading ? (
        <View className="viz-page__loading">
          <Text className="viz-page__loading-text">正在加载图表…</Text>
          {[0, 1, 2].map((index) => (
            <View className="viz-skeleton" key={index}>
              <View className="viz-skeleton__title" />
              <View className={`viz-skeleton__block ${index === 0 ? 'viz-skeleton__block--tall' : ''}`} />
            </View>
          ))}
        </View>
      ) : views.length === 0 ? (
        <View className="viz-page__empty">
          <Text>数据已过期或未找到，请返回对话重新提问。</Text>
        </View>
      ) : (
        views.map((view, index) => (
          <View className="viz-card" key={`${view.type}-${index}`}>
            <View className="viz-card__head">
              <Text className="viz-card__title">{view.title}</Text>
              {view.type !== 'table' && view.unit ? (
                <Text className="viz-card__unit">单位：{view.unit}</Text>
              ) : null}
            </View>

            {view.type === 'table' ? (
              <ScrollView className="viz-table__scroll" scrollX>
                <View className="viz-table">
                  <View className="viz-table__row viz-table__row--head">
                    {view.columns.map((column, columnIndex) => (
                      <View className="viz-table__cell viz-table__cell--head" key={`h-${columnIndex}`}>
                        <Text>{column}</Text>
                      </View>
                    ))}
                  </View>
                  {view.rows.map((row, rowIndex) => (
                    <View className="viz-table__row" key={`r-${rowIndex}`}>
                      {row.map((cell, cellIndex) => (
                        <View className="viz-table__cell" key={`c-${rowIndex}-${cellIndex}`}>
                          <Text>{cell || '-'}</Text>
                        </View>
                      ))}
                    </View>
                  ))}
                </View>
              </ScrollView>
            ) : view.type === 'pie' ? (
              <ChartCanvas chartId={`viz-pie-${index}`} type="pie" items={view.items} height={400} />
            ) : (
              <ChartCanvas
                chartId={`viz-chart-${index}`}
                type={view.type}
                data={{ categories: view.categories, series: view.series }}
                height={460}
              />
            )}
          </View>
        ))
      )}

      <Text className="viz-page__foot">京策云图AI混合模型 · 图表仅供经营参考</Text>
    </View>
  )
}
