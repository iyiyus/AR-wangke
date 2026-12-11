<!-- 第三方账号绑定页（首次第三方登录且未绑定本站账号时进入） -->
<template>
  <div class="flex w-full h-screen">
    <LoginLeftView />

    <div class="relative flex-1">
      <AuthTopBar />

      <div class="auth-right-wrap">
        <div class="form">
          <h3 class="title">绑定账号</h3>
          <p class="sub-title">使用 {{ meta.name }} 登录，请选择绑定方式</p>

          <div class="platform-card">
            <img v-if="avatar" :src="avatar" class="platform-avatar" alt="头像" />
            <div v-else class="platform-avatar platform-fallback" :style="{ background: meta.color }">
              {{ meta.name.slice(0, 1) }}
            </div>
            <div class="flex-1 min-w-0">
              <div class="platform-name">{{ nickname || meta.name + ' 用户' }}</div>
              <div class="platform-tip">{{ meta.name }} 账号尚未绑定本站账号</div>
            </div>
            <span class="platform-tag" :style="{ color: meta.color, borderColor: meta.color }">
              {{ meta.name }}
            </span>
          </div>

          <ElRadioGroup v-model="mode" class="mode-switch">
            <ElRadioButton value="login">已有账号，登录并绑定</ElRadioButton>
            <ElRadioButton value="register">新用户，注册并绑定</ElRadioButton>
          </ElRadioGroup>

          <!-- 登录并绑定 -->
          <ElForm
            v-if="mode === 'login'"
            ref="loginFormRef"
            :model="loginForm"
            :rules="loginRules"
            label-position="top"
            class="mt-4"
            @keyup.enter="submitLogin"
          >
            <ElFormItem prop="account">
              <ElInput v-model.trim="loginForm.account" class="custom-height" placeholder="本站账号" />
            </ElFormItem>
            <ElFormItem prop="pass">
              <ElInput
                v-model.trim="loginForm.pass"
                class="custom-height"
                type="password"
                show-password
                autocomplete="off"
                placeholder="本站密码"
              />
            </ElFormItem>
            <ElButton class="w-full custom-height mt-1" type="primary" :loading="loading" @click="submitLogin">
              登录并绑定
            </ElButton>
          </ElForm>

          <!-- 注册并绑定 -->
          <ElForm
            v-else
            ref="regFormRef"
            :model="regForm"
            :rules="regRules"
            label-position="top"
            class="mt-4"
            @keyup.enter="submitRegister"
          >
            <ElFormItem prop="account">
              <ElInput v-model.trim="regForm.account" class="custom-height" placeholder="设置账号（5-11 位数字）" />
            </ElFormItem>
            <ElFormItem prop="name">
              <ElInput v-model.trim="regForm.name" class="custom-height" placeholder="昵称（选填）" />
            </ElFormItem>
            <ElFormItem prop="pass">
              <ElInput
                v-model.trim="regForm.pass"
                class="custom-height"
                type="password"
                show-password
                autocomplete="new-password"
                placeholder="设置密码（至少 6 位）"
              />
            </ElFormItem>
            <ElFormItem prop="confirm">
              <ElInput
                v-model.trim="regForm.confirm"
                class="custom-height"
                type="password"
                show-password
                autocomplete="new-password"
                placeholder="确认密码"
              />
            </ElFormItem>
            <ElFormItem prop="yqm">
              <ElInput v-model.trim="regForm.yqm" class="custom-height" placeholder="邀请码（由上级代理提供）" />
            </ElFormItem>
            <ElButton class="w-full custom-height mt-1" type="primary" :loading="loading" @click="submitRegister">
              注册并绑定
            </ElButton>
          </ElForm>

          <div class="mt-5 text-sm text-gray-600">
            <span>已绑定过其他账号？</span>
            <RouterLink class="text-theme" :to="{ name: 'Login' }">返回登录</RouterLink>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { ref, reactive, computed } from 'vue'
  import { useRoute, useRouter } from 'vue-router'
  import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
  import { useUserStore } from '@/store/modules/user'
  import { oauthLoginBind, oauthRegisterBind } from '@/api/wk'
  import { oauthPlatformMeta } from '@/utils/oauth'

  defineOptions({ name: 'OAuthBind' })

  const route = useRoute()
  const router = useRouter()
  const userStore = useUserStore()

  const ticket = (route.query.ticket as string) || ''
  const type = (route.query.type as string) || ''
  const nickname = (route.query.nickname as string) || ''
  const avatar = (route.query.avatar as string) || ''
  const meta = computed(() => oauthPlatformMeta(type))

  const mode = ref<'login' | 'register'>('login')
  const loading = ref(false)

  const loginFormRef = ref<FormInstance>()
  const loginForm = reactive({ account: '', pass: '' })
  const loginRules: FormRules = {
    account: [{ required: true, message: '请输入本站账号', trigger: 'blur' }],
    pass: [{ required: true, message: '请输入本站密码', trigger: 'blur' }]
  }

  const regFormRef = ref<FormInstance>()
  const regForm = reactive({ account: '', name: '', pass: '', confirm: '', yqm: '' })
  const regRules: FormRules = {
    account: [
      { required: true, message: '请输入账号', trigger: 'blur' },
      { pattern: /^\d{5,11}$/, message: '账号为 5-11 位数字', trigger: 'blur' }
    ],
    pass: [
      { required: true, message: '请输入密码', trigger: 'blur' },
      { min: 6, message: '密码至少 6 位', trigger: 'blur' }
    ],
    confirm: [
      {
        required: true,
        validator: (_rule, value, callback) => {
          if (!value) return callback(new Error('请再次输入密码'))
          if (value !== regForm.pass) return callback(new Error('两次输入的密码不一致'))
          callback()
        },
        trigger: 'blur'
      }
    ],
    yqm: [{ required: true, message: '请输入邀请码', trigger: 'blur' }]
  }

  const applyLogin = (res: any) => {
    if (!res?.token) throw new Error('登录失败，请重试')
    userStore.setToken(res.token)
    const user = res.user || {}
    userStore.setUserInfo({
      ...user,
      userId: user.uid,
      userName: user.user,
      roles: user.uid === 1 ? ['R_SUPER'] : ['R_USER']
    } as any)
    userStore.setLoginStatus(true)
    ElMessage.success('绑定成功')
    router.replace('/')
  }

  const submitLogin = async () => {
    if (!ticket) return ElMessage.error('授权已过期，请重新使用第三方登录')
    if (!loginFormRef.value) return
    const ok = await loginFormRef.value.validate().catch(() => false)
    if (!ok) return
    loading.value = true
    try {
      const res: any = await oauthLoginBind({ ticket, account: loginForm.account, pass: loginForm.pass })
      applyLogin(res)
    } catch {
      // 错误提示由请求层统一处理
    } finally {
      loading.value = false
    }
  }

  const submitRegister = async () => {
    if (!ticket) return ElMessage.error('授权已过期，请重新使用第三方登录')
    if (!regFormRef.value) return
    const ok = await regFormRef.value.validate().catch(() => false)
    if (!ok) return
    loading.value = true
    try {
      const res: any = await oauthRegisterBind({
        ticket,
        name: regForm.name,
        account: regForm.account,
        pass: regForm.pass,
        yqm: regForm.yqm
      })
      applyLogin(res)
    } catch {
      // 错误提示由请求层统一处理
    } finally {
      loading.value = false
    }
  }
</script>

<style scoped>
  @import '../login/style.css';

  .platform-card {
    display: flex;
    align-items: center;
    gap: 12px;
    margin-top: 22px;
    padding: 12px 14px;
    border-radius: 12px;
    border: 1px solid var(--el-border-color-lighter);
    background: var(--el-fill-color-light);
  }

  .platform-avatar {
    width: 42px;
    height: 42px;
    border-radius: 50%;
    object-fit: cover;
    flex-shrink: 0;
  }

  .platform-fallback {
    display: flex;
    align-items: center;
    justify-content: center;
    color: #fff;
    font-size: 17px;
    font-weight: 700;
  }

  .platform-name {
    font-size: 14px;
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .platform-tip {
    margin-top: 2px;
    font-size: 12px;
    color: var(--el-text-color-secondary);
  }

  .platform-tag {
    flex-shrink: 0;
    padding: 1px 8px;
    border: 1px solid;
    border-radius: 999px;
    font-size: 11px;
  }

  .mode-switch {
    margin-top: 18px;
    width: 100%;
  }

  :deep(.el-radio-group.mode-switch) {
    display: flex;
  }

  :deep(.mode-switch .el-radio-button) {
    flex: 1;
  }

  :deep(.mode-switch .el-radio-button__inner) {
    width: 100%;
    padding: 8px 0;
    font-size: 13px;
  }
</style>
