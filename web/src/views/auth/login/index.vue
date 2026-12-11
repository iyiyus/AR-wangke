<!-- 登录页面 -->
<template>
  <div class="flex w-full h-screen">
    <LoginLeftView />

    <div class="relative flex-1">
      <AuthTopBar />

      <div class="auth-right-wrap">
        <div class="form">
          <h3 class="title">{{ $t('login.title') }}</h3>
          <p class="sub-title">{{ $t('login.subTitle') }}</p>
          <ElForm
            ref="formRef"
            :model="formData"
            :rules="rules"
            :key="formKey"
            @keyup.enter="handleSubmit"
            style="margin-top: 25px"
          >
            <ElFormItem prop="username">
              <ElInput
                class="custom-height"
                :placeholder="$t('login.placeholder.username')"
                v-model.trim="formData.username"
              />
            </ElFormItem>
            <ElFormItem prop="password">
              <ElInput
                class="custom-height"
                :placeholder="$t('login.placeholder.password')"
                v-model.trim="formData.password"
                type="password"
                autocomplete="off"
                show-password
              />
            </ElFormItem>

            <!-- 推拽验证 -->
            <div class="relative pb-5 mt-6">
              <div
                class="relative z-[2] overflow-hidden select-none rounded-lg border border-transparent tad-300"
                :class="{ '!border-[#FF4E4F]': !isPassing && isClickPass }"
              >
                <ArtDragVerify
                  ref="dragVerify"
                  v-model:value="isPassing"
                  :text="$t('login.sliderText')"
                  textColor="var(--art-gray-700)"
                  :successText="$t('login.sliderSuccessText')"
                  progressBarBg="var(--main-color)"
                  :background="isDark ? '#26272F' : '#F1F1F4'"
                  handlerBg="var(--default-box-color)"
                />
              </div>
              <p
                class="absolute top-0 z-[1] px-px mt-2 text-xs text-[#f56c6c] tad-300"
                :class="{ 'translate-y-10': !isPassing && isClickPass }"
              >
                {{ $t('login.placeholder.slider') }}
              </p>
            </div>

            <div class="flex-cb mt-2 text-sm">
              <ElCheckbox v-model="formData.rememberPassword">{{
                $t('login.rememberPwd')
              }}</ElCheckbox>
              <RouterLink class="text-theme" :to="{ name: 'ForgetPassword' }">{{
                $t('login.forgetPwd')
              }}</RouterLink>
            </div>

            <div style="margin-top: 30px">
              <ElButton
                class="w-full custom-height"
                type="primary"
                @click="handleSubmit"
                :loading="loading"
                v-ripple
              >
                {{ $t('login.btnText') }}
              </ElButton>
            </div>

            <div v-if="oauthPlatforms.length" class="mt-6">
              <div class="oauth-divider"><span>第三方登录</span></div>
              <div class="oauth-list">
                <button
                  v-for="p in oauthPlatforms"
                  :key="p.key"
                  type="button"
                  class="oauth-item"
                  :style="{ '--brand': p.color }"
                  :disabled="oauthLoading"
                  @click="handleOAuthLogin(p.key)"
                >
                  <span class="oauth-dot"></span>
                  {{ p.name }}
                </button>
              </div>
            </div>

            <div class="mt-5 text-sm text-gray-600">
              <span>{{ $t('login.noAccount') }}</span>
              <RouterLink class="text-theme" :to="{ name: 'Register' }">{{
                $t('login.register')
              }}</RouterLink>
            </div>
          </ElForm>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
  import AppConfig from '@/config'
  import { useUserStore } from '@/store/modules/user'
  import { useI18n } from 'vue-i18n'
  import { HttpError } from '@/utils/http/error'
  import { login, getOAuthConfig, getOAuthLoginURL } from '@/api/wk'
  import { oauthPlatformList, type OAuthPlatformMeta } from '@/utils/oauth'
  import { ElNotification, ElMessage, ElMessageBox, type FormInstance, type FormRules } from 'element-plus'
  import { useSettingStore } from '@/store/modules/setting'

  defineOptions({ name: 'Login' })

  const settingStore = useSettingStore()
  const { isDark } = storeToRefs(settingStore)
  const { t, locale } = useI18n()
  const formKey = ref(0)

  // 监听语言切换，重置表单
  watch(locale, () => {
    formKey.value++
  })

  const dragVerify = ref()
  const userStore = useUserStore()
  const router = useRouter()
  const route = useRoute()
  const isPassing = ref(false)
  const isClickPass = ref(false)
  const systemName = AppConfig.systemInfo.name
  const formRef = ref<FormInstance>()

  const formData = reactive({
    username: '',
    password: '',
    rememberPassword: true
  })

  const rules = computed<FormRules>(() => ({
    username: [{ required: true, message: t('login.placeholder.username'), trigger: 'blur' }],
    password: [{ required: true, message: t('login.placeholder.password'), trigger: 'blur' }]
  }))

  const loading = ref(false)

  // 第三方登录
  const oauthPlatforms = ref<OAuthPlatformMeta[]>([])
  const oauthLoading = ref(false)

  const loadOAuthConfig = async () => {
    try {
      const cfg: any = await getOAuthConfig()
      oauthPlatforms.value = cfg?.enabled ? oauthPlatformList(cfg.types || []) : []
    } catch {
      oauthPlatforms.value = []
    }
  }

  const handleOAuthLogin = async (type: string) => {
    if (oauthLoading.value) return
    oauthLoading.value = true
    try {
      const res: any = await getOAuthLoginURL({ type })
      if (!res?.url) throw new Error('获取登录地址失败')
      window.location.href = res.url
    } catch (e: any) {
      ElMessage.error(e?.message || '获取登录地址失败')
      oauthLoading.value = false
    }
  }

  onMounted(() => {
    loadOAuthConfig()
    const oauthError = route.query.oauth_error as string
    if (oauthError) {
      ElMessage.error(oauthError)
      router.replace({ path: route.path, query: {} })
    }
  })

  // 登录
  const handleSubmit = async () => {
    if (!formRef.value) return

    try {
      // 表单验证
      const valid = await formRef.value.validate()
      if (!valid) return

      // 拖拽验证
      if (!isPassing.value) {
        isClickPass.value = true
        return
      }

      loading.value = true

      // 登录请求
      const { username, password } = formData

      const res = await login({ account: username, pass: password }) as any

      // 管理员需要二次验证
      if (res.code === 1001) {
        loading.value = false
        resetDragVerify()
        const { value: authPass } = await ElMessageBox.prompt('请输入管理员认证密码', '管理员认证', {
          confirmButtonText: '确认',
          cancelButtonText: '取消',
          inputType: 'password'
        })
        loading.value = true
        const res2 = await login({ account: username, pass: password, auth_pass: authPass }) as any
        if (!res2.token) throw new Error('认证失败')
        userStore.setToken(res2.token)
        userStore.setUserInfo({ ...res2.user, userId: res2.user.uid, userName: res2.user.user, roles: ['R_SUPER'] } as any)
        userStore.setLoginStatus(true)
        showLoginSuccessNotice()
        const redirect = route.query.redirect as string
        router.push(redirect || '/')
        return
      }

      // 验证token
      if (!res.token) {
        throw new Error('Login failed - no token received')
      }

      // 存储 token 和登录状态
      userStore.setToken(res.token)
      userStore.setUserInfo({
        ...res.user,
        userId: res.user.uid,
        userName: res.user.user,
        roles: res.user.uid === 1 ? ['R_SUPER'] : ['R_USER']
      } as any)
      userStore.setLoginStatus(true)

      // 登录成功处理
      showLoginSuccessNotice()

      // 获取 redirect 参数，如果存在则跳转到指定页面，否则跳转到首页
      const redirect = route.query.redirect as string
      router.push(redirect || '/')
    } catch (error) {
      // 处理 HttpError
      if (error instanceof HttpError) {
        // console.log(error.code)
      } else {
        // 处理非 HttpError
        // ElMessage.error('登录失败，请稍后重试')
        console.error('[Login] Unexpected error:', error)
      }
    } finally {
      loading.value = false
      resetDragVerify()
    }
  }

  // 重置拖拽验证
  const resetDragVerify = () => {
    dragVerify.value.reset()
  }

  // 登录成功提示
  const showLoginSuccessNotice = () => {
    setTimeout(() => {
      ElNotification({
        title: t('login.success.title'),
        type: 'success',
        duration: 2500,
        zIndex: 10000,
        message: `${t('login.success.message')}, ${systemName}!`
      })
    }, 1000)
  }
</script>

<style scoped>
  @import './style.css';
</style>

<style lang="scss" scoped>
  :deep(.el-select__wrapper) {
    height: 40px !important;
  }

  .oauth-divider {
    display: flex;
    align-items: center;
    gap: 12px;
    color: var(--el-text-color-secondary);
    font-size: 12px;
  }

  .oauth-divider::before,
  .oauth-divider::after {
    content: '';
    flex: 1;
    height: 1px;
    background: var(--el-border-color-lighter);
  }

  .oauth-list {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    margin-top: 14px;
  }

  .oauth-item {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 0 14px;
    height: 36px;
    border-radius: 999px;
    border: 1px solid var(--el-border-color);
    background: var(--el-bg-color);
    color: var(--el-text-color-primary);
    font-size: 13px;
    cursor: pointer;
    transition: all 0.2s;
  }

  .oauth-item:hover {
    border-color: var(--brand);
    color: var(--brand);
    transform: translateY(-1px);
  }

  .oauth-item:disabled {
    opacity: 0.6;
    cursor: not-allowed;
  }

  .oauth-dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--brand);
  }

  @media (max-width: 768px) {
    :deep(.login-left-view) { display: none !important; }
    input { font-size: 16px !important; }
  }
</style>
