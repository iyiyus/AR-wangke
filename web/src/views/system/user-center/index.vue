<template>
  <div class="p-5">
    <div class="grid grid-cols-1 xl:grid-cols-3 gap-5">
      <!-- 左：账号概览 -->
      <div class="xl:col-span-1">
        <div class="art-card overflow-hidden">
          <div class="profile-hero"></div>
          <div class="px-5 pb-5">
            <div class="-mt-10 flex justify-center">
              <div class="avatar-box">
                <img v-if="avatar" :src="avatar" class="avatar-img" alt="头像" />
                <div v-else class="avatar-img avatar-fallback">{{ avatarText }}</div>
                <ElUpload class="avatar-upload" action="/api/upload" name="file" :show-file-list="false"
                  :headers="uploadHeaders" accept="image/*" :on-success="onAvatarSuccess">
                  <div class="avatar-edit" title="更换头像">
                    <ElIcon><Camera /></ElIcon>
                  </div>
                </ElUpload>
              </div>
            </div>

            <div class="text-center mt-3">
              <div class="text-lg font-bold">{{ info.nickname || info.name || info.user || '未登录' }}</div>
              <div class="text-xs text-g-500 mt-1">UID {{ info.uid ?? '—' }}</div>
            </div>

            <div class="mt-5 pt-4 border-t border-g-300 flex flex-col gap-3">
              <div class="info-row">
                <span class="info-label">账号</span>
                <span class="info-value">{{ info.user || '—' }}</span>
              </div>
              <div class="info-row">
                <span class="info-label">邮箱</span>
                <span class="info-value" :class="{ 'text-g-500': !info.email }">{{ info.email || '未绑定' }}</span>
              </div>
              <div class="info-row">
                <span class="info-label">余额</span>
                <span class="info-value text-theme font-bold">¥ {{ balance }}</span>
              </div>
            </div>

            <p class="text-xs text-g-500 mt-4 leading-relaxed">点击头像可更换，支持 JPG / PNG，建议使用正方形图片。</p>
          </div>
        </div>
      </div>

      <!-- 右：邮箱 / 密码 -->
      <div class="xl:col-span-2 flex flex-col gap-5">
        <div class="art-card p-5">
          <div class="flex items-start gap-3 mb-5">
            <span class="section-icon">
              <ElIcon><Message /></ElIcon>
            </span>
            <div>
              <h3 class="font-bold">修改邮箱</h3>
              <p class="text-xs text-g-500 mt-1">用于找回密码与接收订单通知</p>
            </div>
          </div>

          <ElForm :model="emailForm" label-position="top" class="max-w-lg">
            <ElFormItem label="当前邮箱">
              <ElInput v-model="emailForm.oldEmail" disabled placeholder="未绑定邮箱" />
            </ElFormItem>
            <ElFormItem label="新邮箱">
              <ElInput v-model="emailForm.newEmail" placeholder="请输入新邮箱" clearable />
            </ElFormItem>
            <div class="flex justify-end gap-2">
              <ElButton :disabled="!emailForm.newEmail" @click="emailForm.newEmail = ''">重置</ElButton>
              <ElButton type="primary" :loading="emailLoading" @click="saveEmail">保存修改</ElButton>
            </div>
          </ElForm>
        </div>

        <div class="art-card p-5">
          <div class="flex items-start gap-3 mb-5">
            <span class="section-icon">
              <ElIcon><Lock /></ElIcon>
            </span>
            <div>
              <h3 class="font-bold">修改密码</h3>
              <p class="text-xs text-g-500 mt-1">建议定期更换密码，且不要与其它平台重复</p>
            </div>
          </div>

          <ElForm :model="pwdForm" label-position="top" class="max-w-lg">
            <ElFormItem label="当前密码">
              <ElInput v-model="pwdForm.password" type="password" show-password autocomplete="current-password" />
            </ElFormItem>
            <ElFormItem label="新密码">
              <ElInput v-model="pwdForm.newPassword" type="password" show-password autocomplete="new-password" />
            </ElFormItem>
            <ElFormItem label="确认新密码">
              <ElInput v-model="pwdForm.confirmPassword" type="password" show-password autocomplete="new-password" />
            </ElFormItem>
            <div class="flex justify-end gap-2">
              <ElButton @click="resetPwd">清空</ElButton>
              <ElButton type="primary" :loading="pwdLoading" @click="savePwd">保存修改</ElButton>
            </div>
          </ElForm>
        </div>

        <div class="art-card p-5">
          <div class="flex items-start gap-3 mb-5">
            <span class="section-icon">
              <ElIcon><Link /></ElIcon>
            </span>
            <div>
              <h3 class="font-bold">第三方账号绑定</h3>
              <p class="text-xs text-g-500 mt-1">绑定后可一键快捷登录，无需输入密码</p>
            </div>
          </div>

          <div v-if="!oauthTypes.length" class="oauth-empty">
            {{ oauthEnabled ? '暂无可用的第三方登录方式' : '管理员尚未开启聚合登录' }}
          </div>
          <div v-else class="bind-list">
            <div v-for="p in oauthTypes" :key="p.key" class="bind-row">
              <span class="bind-dot" :style="{ background: p.color }"></span>
              <div class="flex-1 min-w-0">
                <div class="text-sm font-medium">{{ p.name }}</div>
                <div class="text-xs text-g-500 truncate">
                  {{ oauthBindings[p.key] ? '已绑定' + (oauthBindings[p.key].nickname ? '：' + oauthBindings[p.key].nickname : '') : '未绑定' }}
                </div>
              </div>
              <ElButton v-if="oauthBindings[p.key]" size="small" :loading="oauthBusy === p.key" @click="handleUnbind(p)">
                解绑
              </ElButton>
              <ElButton v-else size="small" type="primary" plain :loading="oauthBusy === p.key" @click="handleBind(p)">
                去绑定
              </ElButton>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { ref, reactive, computed, onMounted } from 'vue'
  import { useRoute, useRouter } from 'vue-router'
  import { ElMessage, ElMessageBox, ElIcon } from 'element-plus'
  import { Camera, Message, Lock, Link } from '@element-plus/icons-vue'
  import { useUserStore } from '@/store/modules/user'
  import { getUserInfo, getOAuthBindStatus, getOAuthLoginURL, unbindOAuthAccount } from '@/api/wk'
  import { oauthPlatformList, type OAuthPlatformMeta } from '@/utils/oauth'
  import request from '@/utils/http'

  defineOptions({ name: 'UserCenter' })

  const userStore = useUserStore()
  const route = useRoute()
  const router = useRouter()

  const info = ref<Partial<Api.Auth.UserInfo>>({})
  const avatar = ref('')
  const accessToken = (() => {
    try {
      return JSON.parse(localStorage.getItem('sys-v3.0.1-user') || '{}')?.accessToken || ''
    } catch {
      return ''
    }
  })()
  const uploadHeaders = {
    Authorization: 'Bearer ' + accessToken
  }
  const emailForm = reactive({ oldEmail: '', newEmail: '' })
  const emailLoading = ref(false)

  const pwdForm = reactive({ password: '', newPassword: '', confirmPassword: '' })
  const pwdLoading = ref(false)

  const balance = computed(() => Number(info.value.money || 0).toFixed(2))
  const avatarText = computed(() => (info.value.nickname || info.value.name || info.value.user || 'U').slice(0, 1).toUpperCase())

  // ===== 第三方账号绑定 =====
  const oauthEnabled = ref(false)
  const oauthTypes = ref<OAuthPlatformMeta[]>([])
  const oauthBindings = ref<Record<string, { nickname: string; avatar: string }>>({})
  const oauthBusy = ref('')

  const loadOAuth = async () => {
    try {
      const res: any = await getOAuthBindStatus()
      oauthEnabled.value = !!res?.enabled
      oauthTypes.value = res?.enabled ? oauthPlatformList(res.types || []) : []
      oauthBindings.value = res?.bindings || {}
    } catch {
      oauthTypes.value = []
    }
  }

  const handleBind = async (p: OAuthPlatformMeta) => {
    oauthBusy.value = p.key
    try {
      const res: any = await getOAuthLoginURL({ type: p.key, action: 'bind', redirect: '/system/user-center' })
      if (!res?.url) throw new Error('获取授权地址失败')
      window.location.href = res.url
    } catch (e: any) {
      ElMessage.error(e?.message || '获取授权地址失败')
      oauthBusy.value = ''
    }
  }

  const handleUnbind = async (p: OAuthPlatformMeta) => {
    try {
      await ElMessageBox.confirm(`确定解绑 ${p.name} 账号吗？解绑后将无法使用它快捷登录。`, '解绑确认', {
        type: 'warning',
        confirmButtonText: '解绑',
        cancelButtonText: '取消'
      })
    } catch {
      return
    }
    oauthBusy.value = p.key
    try {
      await unbindOAuthAccount(p.key)
      ElMessage.success('解绑成功')
      await loadOAuth()
    } catch (e: any) {
      ElMessage.error(e?.message || '解绑失败')
    } finally {
      oauthBusy.value = ''
    }
  }

  onMounted(async () => {
    try {
      const d: any = await getUserInfo()
      if (!d) return
      info.value = d
      userStore.setUserInfo(d)
      if (d.email) emailForm.oldEmail = d.email
      if (d.faceimg) avatar.value = d.faceimg
    } catch {}
    loadOAuth()

    const oauthState = route.query.oauth as string
    const oauthError = route.query.oauth_error as string
    if (oauthState === 'bind_success') ElMessage.success('第三方账号绑定成功')
    if (oauthError) ElMessage.error(oauthError)
    if (oauthState || oauthError) router.replace({ path: route.path, query: {} })
  })

  const onAvatarSuccess = async (res: any) => {
    const url = res?.data?.url
    if (!url) return
    try {
      await request.post({ url: '/api/user/avatar', params: { avatar: url } })
      avatar.value = url
      info.value = { ...info.value, faceimg: url }
      userStore.setUserInfo(info.value as Api.Auth.UserInfo)
      ElMessage.success('头像更新成功')
    } catch (e: any) {
      ElMessage.error(e?.message || '更新失败')
    }
  }

  const saveEmail = async () => {
    if (!emailForm.newEmail) return ElMessage.warning('请输入新邮箱')
    emailLoading.value = true
    try {
      await request.post({ url: '/api/user/email', params: { email: emailForm.newEmail } })
      ElMessage.success('邮箱修改成功')
      emailForm.oldEmail = emailForm.newEmail
      info.value = { ...info.value, email: emailForm.newEmail }
      emailForm.newEmail = ''
    } catch (e: any) {
      ElMessage.error(e?.message || '修改失败')
    } finally {
      emailLoading.value = false
    }
  }

  const resetPwd = () => {
    pwdForm.password = ''
    pwdForm.newPassword = ''
    pwdForm.confirmPassword = ''
  }

  const savePwd = async () => {
    if (!pwdForm.password || !pwdForm.newPassword) return ElMessage.warning('请填写完整')
    if (pwdForm.newPassword !== pwdForm.confirmPassword) return ElMessage.warning('两次密码不一致')
    pwdLoading.value = true
    try {
      await request.post({
        url: '/api/user/passwd',
        params: { oldpass: pwdForm.password, newpass: pwdForm.newPassword }
      })
      ElMessage.success('密码修改成功')
      resetPwd()
    } catch (e: any) {
      ElMessage.error(e?.message || '修改失败')
    } finally {
      pwdLoading.value = false
    }
  }
</script>

<style scoped>
  .profile-hero {
    height: 88px;
    background-color: var(--theme-color);
    background-image: linear-gradient(
      135deg,
      var(--theme-color) 0%,
      color-mix(in srgb, var(--theme-color) 70%, #0f172a) 100%
    );
  }

  .avatar-box {
    position: relative;
    width: 84px;
    height: 84px;
  }

  .avatar-img {
    width: 84px;
    height: 84px;
    border-radius: 50%;
    object-fit: cover;
    background: var(--el-bg-color);
    box-shadow: 0 0 0 4px var(--el-bg-color);
  }

  .avatar-fallback {
    display: flex;
    align-items: center;
    justify-content: center;
    font-size: 30px;
    font-weight: 700;
    color: var(--theme-color);
    background: color-mix(in srgb, var(--theme-color) 12%, var(--el-bg-color));
  }

  .avatar-upload {
    position: absolute;
    right: -2px;
    bottom: -2px;
  }

  .avatar-edit {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 26px;
    height: 26px;
    border-radius: 50%;
    background: var(--theme-color);
    color: #fff;
    font-size: 13px;
    cursor: pointer;
    box-shadow: 0 0 0 2px var(--el-bg-color);
    transition: transform 0.2s;
  }

  .avatar-edit:hover {
    transform: scale(1.08);
  }

  .info-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    font-size: 13px;
    min-width: 0;
  }

  .info-label {
    color: var(--el-text-color-secondary);
    flex-shrink: 0;
  }

  .info-value {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .section-icon {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 36px;
    height: 36px;
    flex-shrink: 0;
    border-radius: 8px;
    background: color-mix(in srgb, var(--theme-color) 12%, transparent);
    color: var(--theme-color);
    font-size: 18px;
  }

  .bind-list {
    display: flex;
    flex-direction: column;
    gap: 10px;
    max-width: 640px;
  }

  .bind-row {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 10px 14px;
    border-radius: 10px;
    border: 1px solid var(--el-border-color-lighter);
    background: var(--el-fill-color-lighter);
  }

  .bind-dot {
    width: 10px;
    height: 10px;
    border-radius: 50%;
    flex-shrink: 0;
  }

  .oauth-empty {
    padding: 18px;
    border-radius: 10px;
    border: 1px dashed var(--el-border-color);
    color: var(--el-text-color-secondary);
    font-size: 13px;
    text-align: center;
  }
</style>
