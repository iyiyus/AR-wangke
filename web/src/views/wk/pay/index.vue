<template>
  <div class="pay-page">
    <div class="grid grid-cols-1 lg:grid-cols-3 gap-5">
      <!-- 左：充值主区 -->
      <div class="lg:col-span-2">
        <div class="art-card overflow-hidden">
          <!-- 余额横幅 -->
          <div class="pay-hero px-6 py-7">
            <div class="flex-cb relative z-10">
              <div>
                <div class="text-sm text-white/70">当前账号</div>
                <div class="text-lg font-bold text-white mt-1">{{ userInfo.user || '—' }}</div>
              </div>
              <div class="text-right">
                <div class="text-sm text-white/70">当前余额</div>
                <div class="text-3xl font-bold text-white mt-1">¥ {{ balance }}</div>
              </div>
            </div>
          </div>

          <div v-loading="loadingInfo" class="p-6">
            <!-- 充值金额 -->
            <div class="mb-6">
              <div class="flex-cb mb-3">
                <h4 class="font-bold">充值金额</h4>
                <span class="text-xs text-g-500">支付成功后余额即时到账</span>
              </div>
              <div class="grid grid-cols-3 sm:grid-cols-6 gap-2 mb-3">
                <button v-for="amt in presets" :key="amt" type="button"
                  class="amount-chip" :class="{ 'is-active': Number(form.money) === amt }"
                  @click="form.money = String(amt)">
                  <span class="text-lg font-bold leading-none">{{ amt }}</span>
                  <span class="text-xs opacity-60 mt-1">元</span>
                </button>
              </div>
              <ElInput v-model="form.money" type="number" size="large" placeholder="输入自定义充值金额">
                <template #prepend>¥</template>
              </ElInput>
            </div>

            <!-- 支付方式 -->
            <div class="mb-6">
              <h4 class="font-bold mb-3">支付方式</h4>
              <div v-if="payMethods.length" class="grid grid-cols-1 sm:grid-cols-3 gap-3">
                <div v-for="m in payMethods" :key="m.value"
                  class="pay-method" :class="{ 'is-active': form.type === m.value }"
                  @click="form.type = m.value">
                  <span class="pay-method__icon" :style="{ background: m.color }">{{ m.short }}</span>
                  <div class="min-w-0">
                    <div class="font-medium text-sm">{{ m.label }}</div>
                    <div class="text-xs text-g-500 mt-0.5 truncate">{{ m.desc }}</div>
                  </div>
                  <ElIcon v-if="form.type === m.value" class="ml-auto text-theme shrink-0">
                    <CircleCheckFilled />
                  </ElIcon>
                </div>
              </div>
              <div v-else class="text-sm text-g-500">暂未开启在线支付，请联系管理员开通</div>
            </div>

            <!-- 提交 -->
            <div class="flex-cb gap-3 pt-4 border-t border-g-300">
              <div class="flex items-baseline gap-2">
                <span class="text-sm text-g-500">应付金额</span>
                <span class="text-2xl font-bold text-theme">¥ {{ payAmount }}</span>
              </div>
              <ElButton type="primary" size="large" :loading="loading"
                :disabled="!payMethods.length" @click="handlePay">
                立即支付
              </ElButton>
            </div>
          </div>
        </div>
      </div>

      <!-- 右：说明与入口 -->
      <div class="flex flex-col gap-5">
        <div class="art-card p-5">
          <h4 class="font-bold mb-3">充值说明</h4>
          <ul class="tip-list">
            <li>支付成功后余额自动到账，一般无需等待。</li>
            <li>如付款后余额未变化，请手动刷新页面。</li>
            <li>充值金额不支持退款，请确认金额无误后再支付。</li>
            <li>长时间未到账或支付异常，请提交工单联系客服。</li>
          </ul>

          <div class="mt-5 pt-4 border-t border-g-300">
            <div class="help-list">
              <div class="help-item" @click="router.push('/wk/paylist')">
                <span class="help-item__icon">
                  <ElIcon><Tickets /></ElIcon>
                </span>
                <div class="min-w-0">
                  <div class="text-sm font-medium">充值记录</div>
                  <div class="text-xs text-g-500 mt-0.5">查看历史充值订单与到账状态</div>
                </div>
                <ElIcon class="ml-auto text-g-400 shrink-0"><ArrowRight /></ElIcon>
              </div>
              <div class="help-item" @click="router.push('/wk/gongdan')">
                <span class="help-item__icon">
                  <ElIcon><ChatDotRound /></ElIcon>
                </span>
                <div class="min-w-0">
                  <div class="text-sm font-medium">售后工单</div>
                  <div class="text-xs text-g-500 mt-0.5">充值未到账、金额异常等问题</div>
                </div>
                <ElIcon class="ml-auto text-g-400 shrink-0"><ArrowRight /></ElIcon>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { ref, computed, onMounted } from 'vue'
  import { useRouter } from 'vue-router'
  import { ElMessage, ElIcon } from 'element-plus'
  import { CircleCheckFilled, Tickets, ChatDotRound, ArrowRight } from '@element-plus/icons-vue'
  import { getUserInfo, createPay, getAdminConfig } from '@/api/wk'

  defineOptions({ name: 'WkPay' })

  const router = useRouter()
  const userInfo = ref<Partial<Api.Auth.UserInfo>>({})
  const conf = ref<Record<string, string>>({})
  const loading = ref(false)
  const loadingInfo = ref(true)
  const form = ref({ money: '', type: 'alipay' })

  const presets = [10, 30, 50, 100, 200, 500]

  const balance = computed(() => Number(userInfo.value.money || 0).toFixed(2))
  const payAmount = computed(() => {
    const n = Number(form.value.money)
    return n > 0 ? n.toFixed(2) : '0.00'
  })

  const payMethods = computed(() => {
    const list: { value: string; label: string; desc: string; short: string; color: string }[] = []
    if (conf.value.is_alipay === '1') {
      list.push({ value: 'alipay', label: '支付宝', desc: '跳转支付宝完成付款', short: '支', color: '#1677ff' })
    }
    if (conf.value.is_wxpay === '1') {
      list.push({ value: 'wxpay', label: '微信支付', desc: '扫码或跳转微信付款', short: '微', color: '#07c160' })
    }
    if (conf.value.is_qqpay === '1') {
      list.push({ value: 'qqpay', label: 'QQ 支付', desc: '跳转 QQ 钱包付款', short: 'Q', color: '#12b7f5' })
    }
    return list
  })

  const handlePay = async () => {
    const amount = Number(form.value.money)
    if (!amount || amount <= 0) {
      ElMessage.warning('请输入正确的充值金额')
      return
    }
    if (!form.value.type) {
      ElMessage.warning('请选择支付方式')
      return
    }
    loading.value = true
    try {
      const res = await createPay({ money: form.value.money, type: form.value.type })
      window.open(res.pay_url, '_blank')
    } finally {
      loading.value = false
    }
  }

  onMounted(async () => {
    loadingInfo.value = true
    try {
      ;[userInfo.value, conf.value] = await Promise.all([getUserInfo(), getAdminConfig()])
      if (!payMethods.value.some(m => m.value === form.value.type)) {
        form.value.type = payMethods.value[0]?.value || ''
      }
    } finally {
      loadingInfo.value = false
    }
  })
</script>

<style scoped>
  .pay-hero {
    position: relative;
    background-color: var(--theme-color);
    background-image: linear-gradient(
      135deg,
      var(--theme-color) 0%,
      color-mix(in srgb, var(--theme-color) 72%, #0f172a) 100%
    );
    overflow: hidden;
  }

  .pay-hero::after {
    content: '';
    position: absolute;
    top: -40px;
    right: -20px;
    width: 180px;
    height: 180px;
    border-radius: 50%;
    background: radial-gradient(circle, rgb(255 255 255 / 22%) 0%, transparent 70%);
    pointer-events: none;
  }

  .amount-chip {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 2px;
    padding: 12px 8px;
    border: 1px solid var(--art-card-border);
    border-radius: 8px;
    background: transparent;
    color: inherit;
    cursor: pointer;
    transition: all 0.2s;
  }

  .amount-chip:hover {
    border-color: var(--theme-color);
    color: var(--theme-color);
  }

  .amount-chip.is-active {
    border-color: var(--theme-color);
    background: color-mix(in srgb, var(--theme-color) 10%, transparent);
    color: var(--theme-color);
  }

  .pay-method {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 12px;
    border: 1px solid var(--art-card-border);
    border-radius: 8px;
    cursor: pointer;
    transition: all 0.2s;
  }

  .pay-method:hover {
    border-color: var(--theme-color);
  }

  .pay-method.is-active {
    border-color: var(--theme-color);
    background: color-mix(in srgb, var(--theme-color) 8%, transparent);
  }

  .pay-method__icon {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 34px;
    height: 34px;
    border-radius: 8px;
    color: #fff;
    font-size: 15px;
    font-weight: 700;
    flex-shrink: 0;
  }

  .tip-list {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 0;
    margin: 0;
    list-style: none;
    font-size: 13px;
    color: var(--el-text-color-regular);
  }

  .tip-list li {
    position: relative;
    padding-left: 14px;
    line-height: 1.6;
  }

  .tip-list li::before {
    content: '';
    position: absolute;
    top: 8px;
    left: 2px;
    width: 5px;
    height: 5px;
    border-radius: 50%;
    background: var(--theme-color);
    opacity: 0.7;
  }

  .help-list {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }

  .help-item {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 10px 8px;
    border-radius: 8px;
    cursor: pointer;
    transition: background-color 0.2s;
  }

  .help-item:hover {
    background: color-mix(in srgb, var(--theme-color) 8%, transparent);
  }

  .help-item__icon {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 32px;
    height: 32px;
    flex-shrink: 0;
    border-radius: 8px;
    background: color-mix(in srgb, var(--theme-color) 12%, transparent);
    color: var(--theme-color);
    font-size: 16px;
  }
</style>
