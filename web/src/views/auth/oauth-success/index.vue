<!-- 第三方登录回调结果页 -->
<template>
  <div class="oauth-result-page">
    <div class="oauth-result-card">
      <template v-if="!failed">
        <div class="oauth-spinner"></div>
        <h3 class="title">正在登录</h3>
        <p class="sub">{{ message }}</p>
      </template>
      <template v-else>
        <div class="oauth-fail">!</div>
        <h3 class="title">登录失败</h3>
        <p class="sub">{{ message }}</p>
        <ElButton type="primary" class="mt-4" @click="goLogin">返回登录</ElButton>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { onMounted, ref } from 'vue'
  import { useRoute, useRouter } from 'vue-router'
  import { useUserStore } from '@/store/modules/user'
  import { getUserInfo } from '@/api/wk'

  defineOptions({ name: 'OAuthSuccess' })

  const route = useRoute()
  const router = useRouter()
  const userStore = useUserStore()

  const failed = ref(false)
  const message = ref('正在验证第三方授权…')

  const goLogin = () => router.replace({ name: 'Login' })

  onMounted(async () => {
    const token = (route.query.token as string) || ''
    const redirect = (route.query.redirect as string) || '/'
    if (!token) {
      failed.value = true
      message.value = '缺少登录凭证，请重新使用第三方登录'
      return
    }
    try {
      userStore.setToken(token)
      const info: any = await getUserInfo()
      userStore.setUserInfo({
        ...info,
        userId: info.uid,
        userName: info.user,
        roles: info.uid === 1 ? ['R_SUPER'] : ['R_USER']
      } as any)
      userStore.setLoginStatus(true)
      message.value = '登录成功，正在跳转…'
      router.replace(redirect.startsWith('/') ? redirect : '/')
    } catch (e: any) {
      failed.value = true
      message.value = e?.message || '登录凭证校验失败，请重试'
      userStore.setToken('')
    }
  })
</script>

<style scoped>
  .oauth-result-page {
    display: flex;
    align-items: center;
    justify-content: center;
    min-height: 100vh;
    background: var(--el-bg-color-page);
  }

  .oauth-result-card {
    width: 360px;
    padding: 40px 28px;
    text-align: center;
    border-radius: 16px;
    background: var(--el-bg-color);
    box-shadow: 0 12px 40px rgb(0 0 0 / 8%);
  }

  .oauth-spinner {
    width: 38px;
    height: 38px;
    margin: 0 auto 18px;
    border: 3px solid color-mix(in srgb, var(--theme-color) 20%, transparent);
    border-top-color: var(--theme-color);
    border-radius: 50%;
    animation: oauth-spin 0.8s linear infinite;
  }

  .oauth-fail {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 38px;
    height: 38px;
    margin: 0 auto 18px;
    border-radius: 50%;
    background: color-mix(in srgb, #f56c6c 14%, transparent);
    color: #f56c6c;
    font-size: 20px;
    font-weight: 700;
  }

  .title {
    font-size: 17px;
    font-weight: 700;
  }

  .sub {
    margin-top: 8px;
    font-size: 13px;
    color: var(--el-text-color-secondary);
  }

  @keyframes oauth-spin {
    to {
      transform: rotate(360deg);
    }
  }
</style>
