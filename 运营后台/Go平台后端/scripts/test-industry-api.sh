#!/bin/bash
# 测试行业数据生成 API
set -e

BASE="http://127.0.0.1:8080"

# 1. 登录获取 token
echo "=== 1. Login ==="
LOGIN_RESP=$(curl -s -X POST "$BASE/api/auth/login" \
  -H "Content-Type: application/json" \
  -d '{"username":"admin","password":"admin123"}')

# 提取 token (使用 grep + sed 避免依赖 jq)
TOKEN=$(echo "$LOGIN_RESP" | grep -o '"token":"[^"]*"' | head -1 | sed 's/"token":"//;s/"//')
if [ -z "$TOKEN" ]; then
  echo "Login failed: $LOGIN_RESP"
  exit 1
fi
echo "Token: ${TOKEN:0:20}..."

# 2. 查看当前绑定
echo ""
echo "=== 2. Current binding ==="
curl -s "$BASE/api/industry/binding" \
  -H "Authorization: Bearer $TOKEN"
echo ""

# 3. 调用生成
echo ""
echo "=== 3. Generate ==="
GEN_RESP=$(curl -s -X POST "$BASE/api/industry/data/generate" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json")
echo "Response: $GEN_RESP"

# 4. 轮询状态 (最多 6 分钟)
echo ""
echo "=== 4. Polling (max 6 min) ==="
for i in $(seq 1 72); do
  sleep 5
  LATEST=$(curl -s "$BASE/api/industry/data/latest" \
    -H "Authorization: Bearer $TOKEN")

  STATUS=$(echo "$LATEST" | grep -o '"generateStatus":"[^"]*"' | head -1 | sed 's/"generateStatus":"//;s/"//')

  echo "[$((i*5))s] status=$STATUS"

  if [ "$STATUS" = "succeeded" ]; then
    echo ""
    echo "=== SUCCESS! ==="
    # 显示部分数据
    echo "$LATEST" | head -c 1000
    echo ""
    exit 0
  fi

  if [ "$STATUS" = "failed" ]; then
    echo ""
    echo "=== FAILED! ==="
    echo "$LATEST" | head -c 500
    exit 1
  fi
done

echo "=== TIMEOUT ==="
exit 1
