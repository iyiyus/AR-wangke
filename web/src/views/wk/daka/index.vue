<template>
  <div class="daka-page">
    <!-- 平台单价 -->
    <div class="art-card p-5 mb-5">
      <div class="flex-cb mb-3">
        <h4 class="font-bold">实习打卡</h4>
        <span class="text-g-500 text-sm">余额：<span class="text-theme font-bold">¥ {{ userInfo.money?.toFixed(2) }}</span></span>
      </div>
      <div class="grid grid-cols-3 md:grid-cols-6 lg:grid-cols-11 gap-2">
        <div v-for="(p, key) in prices" :key="key"
          class="px-2 py-2 text-center rounded-md border cursor-pointer duration-200 hover:border-theme hover:bg-theme/5"
          :class="{ '!border-theme bg-theme/10': form.platform === key }"
          @click="selectPlatform(key)">
          <div class="text-xs truncate">{{ p.name }}</div>
          <div class="text-theme font-bold text-sm mt-1">¥{{ p.price }}</div>
        </div>
      </div>
      <div v-if="form.platform" class="mt-3 px-4 py-3 bg-theme/10 rounded-md text-sm text-g-700">
        已选：<b>{{ prices[form.platform]?.name }}</b>（单价 ¥{{ prices[form.platform]?.price }}/天）
      </div>
    </div>

    <!-- 添加/修改订单 -->
    <div class="art-card p-5 mb-5">
      <div class="flex-cb mb-3">
        <h4 class="font-bold">{{ editMode ? '修改订单' : '添加订单' }}</h4>
        <ElButton v-if="editMode" size="small" link @click="resetForm">返回添加</ElButton>
      </div>
      <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
        <ElFormItem label="手机号" class="!mb-0">
          <ElInput v-model="form.phone" placeholder="登录手机号" :disabled="editMode" />
        </ElFormItem>
        <ElFormItem label="登录密码" class="!mb-0">
          <ElInput v-model="form.password" placeholder="登录密码" show-password />
        </ElFormItem>
        <ElFormItem label="姓名" class="!mb-0">
          <ElInput v-model="form.name" placeholder="真实姓名（选填）" />
        </ElFormItem>
        <ElFormItem label="岗位名称" class="!mb-0">
          <ElInput v-model="form.gwName" placeholder="岗位名称（选填）" />
        </ElFormItem>
        <ElFormItem label="打卡地址" class="!mb-0 md:col-span-2">
          <ElInput v-model="form.address" placeholder="打卡定位地址" />
        </ElFormItem>
        <ElFormItem label="经度" class="!mb-0">
          <ElInput v-model="form.lng" placeholder="经度" />
        </ElFormItem>
        <ElFormItem label="纬度" class="!mb-0">
          <ElInput v-model="form.lat" placeholder="纬度" />
        </ElFormItem>
        <ElFormItem class="!mb-0 flex items-end">
          <ElButton type="success" :loading="fetchingInfo" @click="handleFetchInfo">获取信息</ElButton>
        </ElFormItem>
        <ElFormItem label="运行方式" v-if="form.platform === 'xyb'" class="!mb-0">
          <ElRadioGroup v-model="form.runType">
            <ElRadio :value="1">抓包</ElRadio>
            <ElRadio :value="2">账密1号</ElRadio>
            <ElRadio :value="3">绑微1号</ElRadio>
          </ElRadioGroup>
        </ElFormItem>
        <ElFormItem label="上班打卡时间" class="!mb-0">
          <ElTimePicker v-model="form.up_check_time" value-format="HH:mm:ss" placeholder="选择时间" style="width: 100%" />
        </ElFormItem>
        <ElFormItem label="下班打卡" class="!mb-0">
          <div class="flex items-center gap-2">
            <ElSwitch v-model="formOther.down_check" />
            <ElTimePicker v-if="formOther.down_check" v-model="form.down_check_time" value-format="HH:mm:ss"
              placeholder="下班时间" style="width: 140px" />
          </div>
        </ElFormItem>
        <ElFormItem label="打卡周期" class="!mb-0">
          <ElCheckboxGroup v-model="form.check_week">
            <ElCheckbox v-for="(w, i) in weekNames" :key="i" :value="i">{{ w }}</ElCheckbox>
          </ElCheckboxGroup>
        </ElFormItem>
        <ElFormItem label="结束时间" class="!mb-0">
          <ElDatePicker v-model="form.end_time" type="date" value-format="YYYY-MM-DD" placeholder="选择结束日期" style="width: 100%" />
        </ElFormItem>
        <ElFormItem label="日报" class="!mb-0">
          <div class="flex items-center gap-2 w-full">
            <ElSwitch v-model="form.day_paper" active-value="1" inactive-value="0" />
            <ElInputNumber v-model="form.dayMinSize" :min="0" controls-position="right" size="small" class="!w-20" title="最小字数，0表示不限制" />
            <span class="text-g-500 text-xs">-</span>
            <ElInputNumber v-model="form.dayMaxSize" :min="0" controls-position="right" size="small" class="!w-20" title="最大字数，0表示不限制" />
          </div>
        </ElFormItem>
        <ElFormItem label="周报" class="!mb-0">
          <div class="flex items-center gap-2 w-full">
            <ElSwitch v-model="form.week_paper" active-value="1" inactive-value="0" />
            <ElInputNumber v-model="form.weekMinSize" :min="0" controls-position="right" size="small" class="!w-20" title="最小字数，0表示不限制" />
            <span class="text-g-500 text-xs">-</span>
            <ElInputNumber v-model="form.weekMaxSize" :min="0" controls-position="right" size="small" class="!w-20" title="最大字数，0表示不限制" />
          </div>
        </ElFormItem>
        <ElFormItem label="月报" class="!mb-0">
          <div class="flex items-center gap-2 w-full">
            <ElSwitch v-model="form.month_paper" active-value="1" inactive-value="0" />
            <ElInputNumber v-model="form.monthMinSize" :min="0" controls-position="right" size="small" class="!w-20" title="最小字数，0表示不限制" />
            <span class="text-g-500 text-xs">-</span>
            <ElInputNumber v-model="form.monthMaxSize" :min="0" controls-position="right" size="small" class="!w-20" title="最大字数，0表示不限制" />
          </div>
        </ElFormItem>
        <ElFormItem label="遵循法定节假日" class="!mb-0">
          <ElSwitch v-model="form.holiday" />
        </ElFormItem>
      </div>
      <div class="mt-4 flex justify-end">
        <ElButton type="primary" :loading="submitting" :disabled="!form.platform" @click="handleSubmit">
          {{ editMode ? '确认修改' : '确认下单' }}
        </ElButton>
      </div>
    </div>

    <!-- 订单列表 -->
    <div class="art-card p-5">
      <div class="flex-cb mb-4">
        <h4 class="font-bold">我的打卡订单</h4>
        <ElButton size="small" :loading="loading" @click="loadOrders">刷新</ElButton>
      </div>
      <ElTable :data="orders" v-loading="loading" stripe>
        <ElTableColumn prop="id" label="ID" width="60" />
        <ElTableColumn label="平台" width="100">
          <template #default="{ row }">{{ platformName(row.platform) }}</template>
        </ElTableColumn>
        <ElTableColumn prop="phone" label="手机号" width="120" />
        <ElTableColumn prop="address" label="打卡地址" min-width="140" show-overflow-tooltip />
        <ElTableColumn label="打卡时间" width="130">
          <template #default="{ row }">{{ row.up_check_time || '-' }}<template v-if="row.down_check_time"> / {{ row.down_check_time }}</template></template>
        </ElTableColumn>
        <ElTableColumn label="周期" width="90">
          <template #default="{ row }">{{ weekText(row.check_week) }}</template>
        </ElTableColumn>
        <ElTableColumn prop="end_time" label="结束时间" width="110" />
        <ElTableColumn label="剩余" width="70">
          <template #default="{ row }">
            <span :class="row.expired ? 'text-g-400' : 'text-theme font-bold'">{{ row.expired ? '已到期' : row.day + '天' }}</span>
          </template>
        </ElTableColumn>
        <ElTableColumn label="报告" width="100">
          <template #default="{ row }">
            {{ row.day_paper ? '日' : '' }}{{ row.week_paper ? '周' : '' }}{{ row.month_paper ? '月' : '' }}
            <span v-if="!row.day_paper && !row.week_paper && !row.month_paper" class="text-g-400">无</span>
          </template>
        </ElTableColumn>
        <ElTableColumn label="状态" width="90">
          <template #default="{ row }">
            <ElTag :type="row.code == 1 ? 'success' : 'info'" size="small">{{ row.code == 1 ? '运行中' : '已暂停' }}</ElTag>
          </template>
        </ElTableColumn>
        <ElTableColumn label="操作" width="110" fixed="right">
          <template #default="{ row }">
            <ElDropdown trigger="click" @command="(cmd) => handleCommand(cmd, row)">
              <ElButton size="small" link type="primary">操作</ElButton>
              <template #dropdown>
                <ElDropdownMenu>
                  <ElDropdownItem v-if="row.platform === 'xyb' && Number(row.runType) === 2" command="bindWx">升级绑微</ElDropdownItem>
                  <ElDropdownItem command="nowCheck">立即打卡</ElDropdownItem>
                  <ElDropdownItem command="log">查看日志</ElDropdownItem>
                  <ElDropdownItem command="pic">专属图库</ElDropdownItem>
                  <ElDropdownItem command="toggle">{{ row.code == 1 ? '暂停打卡' : '启动打卡' }}</ElDropdownItem>
                  <ElDropdownItem command="wxpush">微信推送</ElDropdownItem>
                  <ElDropdownItem v-if="paperPlatforms.includes(row.platform)" command="papers">补卡/报告</ElDropdownItem>
                  <ElDropdownItem v-if="paperPlatforms.includes(row.platform)" command="asyncTask">补卡/报告记录</ElDropdownItem>
                  <ElDropdownItem command="comment">问题反馈</ElDropdownItem>
                  <ElDropdownItem command="edit">编辑订单</ElDropdownItem>
                  <ElDropdownItem command="del" divided>删除订单</ElDropdownItem>
                </ElDropdownMenu>
              </template>
            </ElDropdown>
          </template>
        </ElTableColumn>
      </ElTable>
    </div>

    <!-- 补报告弹窗 -->
    <ElDialog v-model="buPapersVisible" title="补报告" width="420">
      <ElForm label-width="90px">
        <ElFormItem label="类型">
          <ElSelect v-model="buPapersForm.levelName" style="width: 100%">
            <ElOption label="日报" value="日报" />
            <ElOption label="周报" value="周报" />
            <ElOption label="月报" value="月报" />
            <ElOption label="总结" value="总结" />
            <ElOption label="上班打卡" value="上班打卡" />
            <ElOption label="下班打卡" value="下班打卡" />
            <ElOption label="上下班打卡" value="上下班打卡" />
          </ElSelect>
        </ElFormItem>
        <ElFormItem label="开始时间"><ElDatePicker v-model="buPapersForm.startTime" type="date" value-format="YYYY-MM-DD" style="width: 100%" /></ElFormItem>
        <ElFormItem label="结束时间"><ElDatePicker v-model="buPapersForm.endTime" type="date" value-format="YYYY-MM-DD" style="width: 100%" /></ElFormItem>
      </ElForm>
      <template #footer>
        <ElButton @click="buPapersVisible = false">取消</ElButton>
        <ElButton type="primary" :loading="buPapersLoading" @click="submitBuPapers">提交</ElButton>
      </template>
    </ElDialog>

    <!-- 打卡日志弹窗 -->
    <ElDialog v-model="logVisible" title="打卡日志" width="560">
      <div v-if="logLoading" class="py-6 text-center text-g-500">加载中...</div>
      <pre v-else class="log-body">{{ logText }}</pre>
    </ElDialog>

    <!-- 微信推送弹窗 -->
    <ElDialog v-model="wxVisible" title="微信推送" width="460">
      <div v-if="wxLoading" class="py-6 text-center text-g-500">加载中...</div>
      <div v-else class="flex flex-col items-center gap-4">
        <img v-if="wxQr" :src="wxQr" class="w-44 h-44 object-contain border rounded" alt="微信推送二维码" />
        <div class="text-xs text-g-500 w-full">扫码关注后，填写推送地址保存即可开启微信推送。</div>
        <ElInput v-model="wxForm.wxpush" placeholder="https://push.showdoc.com.cn/server/api/push/..." clearable />
      </div>
      <template #footer>
        <ElButton @click="wxVisible = false">取消</ElButton>
        <ElButton type="primary" :loading="wxSaving" :disabled="wxLoading" @click="saveWxPush">保存</ElButton>
      </template>
    </ElDialog>

    <!-- 补卡/报告记录弹窗 -->
    <ElDialog v-model="taskVisible" title="补卡/报告记录" width="560">
      <div v-if="taskLoading" class="py-6 text-center text-g-500">加载中...</div>
      <div v-else-if="!taskList.length" class="py-6 text-center text-g-500">暂无记录</div>
      <div v-else class="max-h-100 overflow-auto">
        <div v-for="(t, i) in taskList" :key="i" class="py-2 border-b last:border-b-0 text-sm">
          <div class="flex-cb">
            <span class="font-bold">{{ t.taskName }}</span>
            <ElTag size="small" :type="t.code == 1 ? 'warning' : t.code == 2 ? 'primary' : 'info'">{{ t.statusText }}</ElTag>
          </div>
          <div class="text-g-600 text-xs mt-1">类型：{{ t.levelName || '-' }}</div>
          <div class="text-g-600 text-xs mt-1">日期范围：{{ t.startTime || '-' }} 至 {{ t.endTime || '-' }}</div>
          <div class="text-g-600 text-xs mt-1">下单时间：{{ t.createTime || '-' }}　结束时间：{{ t.recEndTime || '-' }}</div>
          <div class="text-g-600 text-xs mt-1">更新时间：{{ t.updateTime || '-' }}</div>
          <div v-if="t.taskMsg" class="text-g-600 text-xs mt-1 break-all">运行日志：{{ t.taskMsg }}</div>
        </div>
      </div>
    </ElDialog>

    <!-- 问题反馈弹窗 -->
    <ElDialog v-model="commentVisible" title="问题反馈" width="560">
      <div class="flex gap-2 mb-4 items-start">
        <ElInput v-model="commentQuestion" type="textarea" :rows="3" placeholder="请描述遇到的问题（订单号、平台、现象等）" />
        <ElButton type="primary" :loading="commentSubmitting" @click="submitComment">提交</ElButton>
      </div>
      <div class="text-xs text-g-500 mb-2">反馈记录</div>
      <div v-if="commentLoading" class="py-4 text-center text-g-500">加载中...</div>
      <div v-else-if="!commentList.length" class="py-4 text-center text-g-500">暂无反馈记录</div>
      <div v-else class="max-h-80 overflow-auto">
        <div v-for="(c, i) in commentList" :key="i" class="py-2 border-b last:border-b-0 text-sm">
          <div class="flex-cb text-xs text-g-500">
            <span>#{{ c.id ?? '' }}</span>
            <span>{{ c.createTime || '-' }}</span>
          </div>
          <div class="mt-1 break-all">{{ c.question || '-' }}</div>
          <div v-if="c.answer" class="mt-1 text-g-700 text-xs break-all">回复：{{ c.answer }}</div>
          <div v-else class="mt-1 text-g-400 text-xs">未回复</div>
        </div>
      </div>
    </ElDialog>
  </div>
</template>

<script setup lang="ts">
  import { ref, reactive, onMounted } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import { dakaApi, getUserInfo } from '@/api/wk'

  defineOptions({ name: 'WkDaka' })

  const userInfo = ref<Partial<Api.Auth.UserInfo>>({})
  const prices = ref<Record<string, any>>({})
  const weekNames = ['周一', '周二', '周三', '周四', '周五', '周六', '周日']
  const platforms: Record<string, string> = {
    zxjy: '职校家园', qzt: '黔职通', xyb: '校友帮', gxy: '工学云', xxy: '习讯云',
    xxt: '学习通', hzj: '慧职教', gxzy: '广西职业', jxzhjy: '江西智慧教育', cxy: '成学云', bx: '博行'
  }
  // 源台仅这些平台提供补卡/报告及记录
  const paperPlatforms = ['zxjy', 'qzt', 'gxy', 'xyb', 'xxy', 'xxt']
  const picBaseUrl = 'http://location.copilotai.top:4000/#/picDatabases'
  const wxpushReg = /^https:\/\/push\.showdoc\.com\.cn\/server\/api\/push\/.+$/

  const defaultForm = () => ({
    platform: '', phone: '', password: '', name: '', gwName: '', address: '',
    addressOld: '', country: '', province: '', city: '', adcode: '',
    lng: '', lat: '',
    up_check_time: '', down_check_time: '', check_week: [] as number[],
    end_time: '', day_paper: '0', week_paper: '0', month_paper: '0', runType: 2,
    holiday: false, weekPaperSubmitWeek: 7, monthPaperSubmitMonth: 0,
    dayMinSize: 0, dayMaxSize: 0, weekMinSize: 0, weekMaxSize: 0, monthMinSize: 0, monthMaxSize: 0
  })
  const form = reactive(defaultForm())
  const formOther = reactive({ down_check: false })
  const fetchingInfo = ref(false)
  const editMode = ref(false)
  const editId = ref(0)

  const orders = ref<any[]>([])
  const loading = ref(false)
  const submitting = ref(false)

  const buPapersVisible = ref(false)
  const buPapersLoading = ref(false)
  const buPapersForm = reactive({ id: 0, levelName: '日报', startTime: '', endTime: '' })
  const logVisible = ref(false)
  const logLoading = ref(false)
  const logText = ref('')

  const wxVisible = ref(false)
  const wxLoading = ref(false)
  const wxSaving = ref(false)
  const wxQr = ref('')
  const wxForm = reactive({ id: 0, wxpush: '' })
  const taskVisible = ref(false)
  const taskLoading = ref(false)
  const taskList = ref<any[]>([])
  const commentVisible = ref(false)
  const commentLoading = ref(false)
  const commentSubmitting = ref(false)
  const commentQuestion = ref('')
  const commentForm = reactive({ id: 0, phone: '', platform: '' })
  const commentList = ref<any[]>([])

  const platformName = (k: string) => platforms[k] || k

  const weekText = (s: string) => {
    if (!s) return '-'
    return s.split(',').map((n: string) => weekNames[Number(n)]).filter(Boolean).join('、') || '-'
  }

  const selectPlatform = (key: string) => {
    form.platform = key
    formOther.down_check = false
  }

  // 获取信息：调用源台 search-phone，按平台回填表单字段
  const pick = (o: any, ...keys: string[]): string => {
    for (const k of keys) {
      const v = o?.[k]
      if (v !== undefined && v !== null && v !== '') return String(v)
    }
    return ''
  }
  const handleFetchInfo = async () => {
    if (!form.platform) return ElMessage.warning('请先选择平台')
    if (!form.phone || !form.password) return ElMessage.warning('请填写手机号和密码')
    fetchingInfo.value = true
    try {
      const res: any = await dakaApi('searchPhoneInfo', {
        platform: form.platform, phone: form.phone, password: form.password
      })
      if (res?.code !== 0) {
        return ElMessage.error(res?.msg || '获取失败')
      }
      const d = res.data || {}
      const p = form.platform
      // 校友帮(xyb) 账密1号：姓名/岗位/项目在 checkOrder 内
      const co: any = d.checkOrder || {}
      // 姓名
      const nm = pick(d, 'name') || co.name
      if (nm) form.name = nm
      // 岗位名称（各平台字段不同）
      const gw = pick(d, 'gwName', 'jobName', 'customizedGwName') || co.gwName
      if (gw) form.gwName = gw
      // 经纬度
      const lng = pick(d, 'lng', 'longitude')
      const lat = pick(d, 'lat', 'latitude')
      if (lng) form.lng = lng
      if (lat) form.lat = lat
      // 地址（部分平台在 address / officialAddress / jobAddress）
      const addr = pick(d, 'address', 'officialAddress', 'jobAddress')
      if (addr) form.address = addr
      // 源台下单必填的地区信息（获取信息返回的顶层字段）
      if (d.addressOld) form.addressOld = d.addressOld
      if (d.country) form.country = d.country
      if (d.province) form.province = d.province
      if (d.city) form.city = d.city
      if (d.adcode) form.adcode = d.adcode
      // 部分平台“获取信息”会带出字数要求（checkOrder 内）
      if (co.dailyLeastWordNum != null) form.dayMinSize = Number(co.dailyLeastWordNum) || 0
      if (co.weeklyLeastWordNum != null) form.weekMinSize = Number(co.weeklyLeastWordNum) || 0
      if (co.monthlyLeastWordNum != null) form.monthMinSize = Number(co.monthlyLeastWordNum) || 0
      // 上班/下班打卡时间
      const up = pick(d, 'up_check_time', 'checkInTime')
      const down = pick(d, 'down_check_time', 'checkOutTime')
      if (up) form.up_check_time = up
      if (down) { form.down_check_time = down; formOther.down_check = true }
      // 结束时间
      const et = pick(d, 'end_time', 'endTime')
      if (et) form.end_time = et
      // 打卡周期（qzt 返回 weekList，需 -2 换算；这里仅做逗号透传，用户可按需调整）
      const wk = d.check_week || d.weekList
      if (typeof wk === 'string' && wk) {
        form.check_week = wk.split(',').map((x: string) => Number(x.trim())).filter((n: number) => !isNaN(n) && n >= 0)
      }
      // 报告开关（xyb 在 checkOrder 内；其他平台在顶层，1=开 2=关）
      if (co.needDailyBlogs !== undefined) form.day_paper = co.needDailyBlogs ? '1' : '0'
      if (co.needWeeklyBlogs !== undefined) form.week_paper = co.needWeeklyBlogs ? '1' : '0'
      if (co.needMonthlyBlogs !== undefined) form.month_paper = co.needMonthlyBlogs ? '1' : '0'
      const paperOn = (v: any) => String(p === 'gxzy' ? (v == 2 ? 1 : 0) : (v == 1 ? 1 : 0))
      if (co.needDailyBlogs === undefined && d.day_paper !== undefined) form.day_paper = paperOn(d.day_paper)
      if (co.needWeeklyBlogs === undefined && d.week_paper !== undefined) form.week_paper = paperOn(d.week_paper)
      if (co.needMonthlyBlogs === undefined && d.month_paper !== undefined) form.month_paper = paperOn(d.month_paper)
      ElMessage.success(res.msg || '获取成功，请核对并补充信息')
    } catch (e: any) {
      ElMessage.error(e?.message || '网络错误，请重试')
    } finally {
      fetchingInfo.value = false
    }
  }

  const loadPrices = async () => {
    try {
      const res: any = await dakaApi('price')
      if (res?.code === 0) prices.value = res.data
    } catch (e) { /* 静默 */ }
  }

  const loadOrders = async () => {
    loading.value = true
    try {
      const res: any = await dakaApi('order')
      if (res?.code === 0) orders.value = res.data || []
      else ElMessage.error(res?.msg || '加载失败')
    } catch (e: any) {
      ElMessage.error(e?.message || '加载失败')
    } finally {
      loading.value = false
    }
  }

  const resetForm = () => {
    Object.assign(form, defaultForm())
    editMode.value = false
    editId.value = 0
    formOther.down_check = false
  }

  const handleSubmit = async () => {
    if (!form.platform) return ElMessage.warning('请选择平台')
    if (!form.phone || !form.password) return ElMessage.warning('请填写手机号和密码')
    if (!form.address) return ElMessage.warning('请填写打卡地址')
    if (!form.lng || !form.lat) return ElMessage.warning('请点击"获取信息"或手动填写经纬度')
    if (!form.addressOld || !form.country || !form.province || !form.city || !form.adcode)
      return ElMessage.warning('请先点击"获取信息"补全地区信息')
    if (!form.up_check_time && form.platform !== 'zxjy') return ElMessage.warning('请选择上班打卡时间')
    if (!form.check_week.length) return ElMessage.warning('请选择打卡周期')
    if (!form.end_time) return ElMessage.warning('请选择结束时间')
    submitting.value = true
    try {
      const params: Record<string, any> = {
        platform: form.platform,
        phone: form.phone,
        password: form.password,
        name: form.name,
        gwName: form.gwName,
        address: form.address,
        addressOld: form.addressOld,
        country: form.country,
        province: form.province,
        city: form.city,
        adcode: form.adcode,
        lng: form.lng,
        lat: form.lat,
        up_check_time: form.platform === 'zxjy' ? '' : form.up_check_time,
        down_check_time: formOther.down_check ? form.down_check_time : '',
        check_week: form.check_week.join(','),
        end_time: form.end_time,
        day_paper: Number(form.day_paper),
        week_paper: Number(form.week_paper),
        month_paper: Number(form.month_paper),
        holiday: form.holiday ? 1 : 2,
        weekPaperSubmitWeek: form.weekPaperSubmitWeek,
        monthPaperSubmitMonth: form.monthPaperSubmitMonth,
        paperNumSetting: JSON.stringify({
          day: { minSize: Number(form.dayMinSize) || 0, maxSize: Number(form.dayMaxSize) || 0 },
          week: { minSize: Number(form.weekMinSize) || 0, maxSize: Number(form.weekMaxSize) || 0 },
          month: { minSize: Number(form.monthMinSize) || 0, maxSize: Number(form.monthMaxSize) || 0 },
          summary: { minSize: 0, maxSize: 0 }
        }),
        runType: form.runType
      }
      let res: any
      if (editMode.value) {
        params.id = editId.value
        res = await dakaApi('edit', { form: params })
      } else {
        res = await dakaApi('add', { form: params })
      }
      if (res?.code === 0) {
        ElMessage.success(res.msg || (editMode.value ? '修改成功' : '添加成功'))
        resetForm()
        loadOrders()
        userInfo.value = await getUserInfo()
      } else {
        ElMessage.error(res?.msg || '操作失败')
      }
    } catch (e: any) {
      ElMessage.error(e?.message || '操作失败')
    } finally {
      submitting.value = false
    }
  }

  const nowCheck = async (row: any) => {
    await ElMessageBox.confirm(`立即为「${platformName(row.platform)} ${row.phone}」打卡？将按单价扣费。`, '立即打卡', { type: 'warning' })
    const res: any = await dakaApi('nowCheck', { id: row.id, platform: row.platform })
    if (res?.code === 0) {
      ElMessage.success(res.msg || '打卡成功')
      loadOrders()
      userInfo.value = await getUserInfo()
    } else {
      ElMessage.error(res?.msg || '打卡失败')
    }
  }

  const openBuPapers = (row: any) => {
    buPapersForm.id = row.id
    buPapersForm.levelName = row.platform === 'qzt' ? '周报' : '日报'
    buPapersForm.startTime = ''
    buPapersForm.endTime = ''
    buPapersVisible.value = true
  }

  const submitBuPapers = async () => {
    if (!buPapersForm.startTime || !buPapersForm.endTime) return ElMessage.warning('请选择时间范围')
    buPapersLoading.value = true
    try {
      const res: any = await dakaApi('buPapers', {
        id: buPapersForm.id, levelName: buPapersForm.levelName,
        startTime: buPapersForm.startTime, endTime: buPapersForm.endTime
      })
      if (res?.code === 0) {
        ElMessage.success('补报告成功')
        buPapersVisible.value = false
      } else {
        ElMessage.error(res?.msg || '补报告失败')
      }
    } catch (e: any) {
      ElMessage.error(e?.message || '补报告失败')
    } finally {
      buPapersLoading.value = false
    }
  }

  const openEdit = async (row: any) => {
    editMode.value = true
    editId.value = row.id
    form.platform = row.platform
    form.phone = row.phone
    form.password = row.password
    form.name = row.name || ''
    form.gwName = row.gwName || ''
    form.address = row.address || ''
    form.addressOld = row.addressOld || ''
    form.country = row.country || ''
    form.province = row.province || ''
    form.city = row.city || ''
    form.adcode = row.adcode || ''
    form.lng = row.lng || ''
    form.lat = row.lat || ''
    form.runType = Number(row.runType) || 2
    form.up_check_time = row.up_check_time || ''
    form.down_check_time = row.down_check_time || ''
    formOther.down_check = !!row.down_check_time
    form.check_week = row.check_week ? row.check_week.split(',').map(Number) : []
    form.end_time = row.end_time || ''
    form.day_paper = String(row.day_paper || 0)
    form.week_paper = String(row.week_paper || 0)
    form.month_paper = String(row.month_paper || 0)
    form.weekPaperSubmitWeek = Number(row.weekPaperSubmitWeek) || 7
    form.monthPaperSubmitMonth = Number(row.monthPaperSubmitMonth) || 0
    form.holiday = Number(row.holiday) === 1
    // 报告字数配置回填
    try {
      const pns = row.paperNumSetting ? (typeof row.paperNumSetting === 'string' ? JSON.parse(row.paperNumSetting) : row.paperNumSetting) : null
      if (pns) {
        form.dayMinSize = Number(pns.day?.minSize) || 0
        form.dayMaxSize = Number(pns.day?.maxSize) || 0
        form.weekMinSize = Number(pns.week?.minSize) || 0
        form.weekMaxSize = Number(pns.week?.maxSize) || 0
        form.monthMinSize = Number(pns.month?.minSize) || 0
        form.monthMaxSize = Number(pns.month?.maxSize) || 0
      }
    } catch { /* 忽略解析失败 */ }
    // 再从源台取一次完整订单，仅补全本地缺失字段（失败不影响编辑）
    try {
      const res: any = await dakaApi('querySourceOrder', { id: row.id })
      if (!editMode.value || editId.value !== row.id) return
      const src = res?.code === 0 && res.data && typeof res.data === 'object' ? res.data : null
      if (!src) return
      const fill = (cur: string, val: any) => (cur ? cur : val !== undefined && val !== null ? String(val) : '')
      form.password = fill(form.password, src.password)
      form.name = fill(form.name, src.name)
      form.gwName = fill(form.gwName, src.gwName)
      form.address = fill(form.address, src.address)
      form.addressOld = fill(form.addressOld, src.addressOld)
      form.country = fill(form.country, src.country)
      form.province = fill(form.province, src.province)
      form.city = fill(form.city, src.city)
      form.adcode = fill(form.adcode, src.adcode)
      form.lng = fill(form.lng, src.lng)
      form.lat = fill(form.lat, src.lat)
      form.up_check_time = fill(form.up_check_time, src.up_check_time)
      form.down_check_time = fill(form.down_check_time, src.down_check_time)
      if (src.down_check_time) formOther.down_check = true
      form.end_time = fill(form.end_time, src.end_time)
      if (!form.check_week.length && src.check_week) {
        form.check_week = String(src.check_week).split(',').map((x: string) => Number(x.trim())).filter((n: number) => !isNaN(n))
      }
    } catch { /* 静默回退本地订单 */ }
  }

  const openLog = async (row: any) => {
    logVisible.value = true
    logLoading.value = true
    logText.value = ''
    try {
      const res: any = await dakaApi('getLog', { id: row.id })
      logText.value = JSON.stringify(res, null, 2)
    } catch (e: any) {
      logText.value = e?.message || '日志获取失败'
    } finally {
      logLoading.value = false
    }
  }

  const delOrder = async (row: any) => {
    await ElMessageBox.confirm('删除后源台订单将取消，剩余天数将退款。确认删除？', '删除订单', { type: 'warning' })
    const res: any = await dakaApi('del', { id: row.id })
    if (res?.code === 0) {
      ElMessage.success(res.msg || '删除成功')
      loadOrders()
      userInfo.value = await getUserInfo()
    } else {
      ElMessage.error(res?.msg || '删除失败')
    }
  }

  const handleCommand = (cmd: string, row: any) => {
    switch (cmd) {
      case 'bindWx': bindWx(row); break
      case 'nowCheck': nowCheck(row); break
      case 'log': openLog(row); break
      case 'pic': copyPicUrl(row); break
      case 'toggle': toggleCheck(row); break
      case 'wxpush': openWxPush(row); break
      case 'papers': openBuPapers(row); break
      case 'asyncTask': openAsyncTask(row); break
      case 'comment': openComment(row); break
      case 'edit': openEdit(row); break
      case 'del': delOrder(row); break
    }
  }

  const bindWx = async (row: any) => {
    try {
      await ElMessageBox.confirm('升级绑微将一次性扣费且该订单后续单价变为 5 倍，确认继续？', '升级绑微', { type: 'warning' })
    } catch { return }
    try {
      const res: any = await dakaApi('bindWx', { id: row.id })
      if (res?.code === 0) {
        ElMessage.success(res.msg || '绑定成功')
        loadOrders()
      } else {
        ElMessage.error(res?.msg || '绑定失败')
      }
    } catch (e: any) {
      ElMessage.error(e?.message || '绑定失败')
    }
  }

  const copyText = async (text: string) => {
    try {
      await navigator.clipboard.writeText(text)
      return true
    } catch {
      try {
        const ta = document.createElement('textarea')
        ta.value = text
        ta.style.position = 'fixed'
        ta.style.opacity = '0'
        document.body.appendChild(ta)
        ta.select()
        const ok = document.execCommand('copy')
        document.body.removeChild(ta)
        return ok
      } catch {
        return false
      }
    }
  }

  const copyPicUrl = async (row: any) => {
    const url = `${picBaseUrl}?phone=${encodeURIComponent(row.phone || '')}&password=${encodeURIComponent(String(row.password || ''))}&platform=${encodeURIComponent(row.platform || '')}`
    if (await copyText(url)) {
      ElMessage.success('专属图库地址已复制')
    } else {
      ElMessage.error('复制失败，请手动复制：' + url)
    }
  }

  const toggleCheck = async (row: any) => {
    const code = Number(row.code) === 1 ? 2 : 1
    try {
      await ElMessageBox.confirm(`账号：${row.phone}，是否要${code === 1 ? '启动' : '暂停'}订单？`, code === 1 ? '启动打卡' : '暂停打卡', { type: 'warning' })
    } catch { return }
    try {
      const res: any = await dakaApi('changeCheckCode', { id: row.id, code })
      if (res?.code === 0) {
        ElMessage.success(res.msg || (code === 1 ? '启动成功' : '暂停成功'))
        loadOrders()
      } else {
        ElMessage.error(res?.msg || '操作失败')
      }
    } catch (e: any) {
      ElMessage.error(e?.message || '操作失败')
    }
  }

  // 本地 wxpush 字段为 JSON 字符串（如 {"wxpush":"https://..."}），兼容纯字符串
  const parseWxpush = (v: any): string => {
    if (!v) return ''
    if (typeof v === 'object') return String(v.wxpush || '')
    const str = String(v)
    try {
      const obj = JSON.parse(str)
      if (obj && typeof obj === 'object') return String(obj.wxpush || '')
    } catch { /* 纯字符串 */ }
    return wxpushReg.test(str) ? str : ''
  }

  const openWxPush = async (row: any) => {
    wxForm.id = row.id
    wxForm.wxpush = parseWxpush(row.wxpush)
    wxQr.value = ''
    wxVisible.value = true
    wxLoading.value = true
    try {
      const res: any = await dakaApi('getWxPush', { id: row.id })
      if (res?.code === 0 && res.data) {
        wxQr.value = res.data.img || res.data.qrcode || res.data.url || ''
      } else if (res?.msg) {
        ElMessage.error(res.msg)
      }
    } catch (e: any) {
      ElMessage.error(e?.message || '获取二维码失败')
    } finally {
      wxLoading.value = false
    }
  }

  const saveWxPush = async () => {
    const url = wxForm.wxpush.trim()
    if (!wxpushReg.test(url)) return ElMessage.warning('请填写正确的推送地址（https://push.showdoc.com.cn/server/api/push/...）')
    wxSaving.value = true
    try {
      const res: any = await dakaApi('setWxPush', { id: wxForm.id, wxpush: url })
      if (res?.code === 0) {
        ElMessage.success(res.msg || '保存成功')
        wxVisible.value = false
        loadOrders()
      } else {
        ElMessage.error(res?.msg || '保存失败')
      }
    } catch (e: any) {
      ElMessage.error(e?.message || '保存失败')
    } finally {
      wxSaving.value = false
    }
  }

  const openAsyncTask = async (row: any) => {
    taskVisible.value = true
    taskLoading.value = true
    taskList.value = []
    try {
      const res: any = await dakaApi('asyncTask', { id: row.id })
      if (res?.code === 0) {
        const arr = Array.isArray(res.data) ? res.data : []
        taskList.value = arr.filter((m: any) => m && m.taskName).map((m: any) => {
          let td: any = {}
          try {
            td = typeof m.taskData === 'string' ? JSON.parse(m.taskData || '{}') : (m.taskData || {})
          } catch { td = {} }
          const code = Number(m.code)
          return {
            taskName: String(m.taskName || ''),
            levelName: String(td.levelName || m.levelName || ''),
            startTime: String(td.startTime || m.startTime || ''),
            endTime: String(td.endTime || m.endTime || ''),
            code,
            statusText: code === 1 ? '待执行' : code === 2 ? '执行中' : '已关闭',
            createTime: String(m.createTime || ''),
            recEndTime: String(m.endTime || ''),
            updateTime: String(m.updateTime || ''),
            taskMsg: String(m.taskMsg || '')
          }
        })
      } else {
        ElMessage.error(res?.msg || '获取记录失败')
      }
    } catch (e: any) {
      ElMessage.error(e?.message || '获取记录失败')
    } finally {
      taskLoading.value = false
    }
  }

  const loadComments = async () => {
    commentLoading.value = true
    try {
      const res: any = await dakaApi('commentList', { id: commentForm.id })
      if (res?.code === 0) {
        const d = res.data
        const raw = Array.isArray(d) ? d : Array.isArray(d?.data) ? d.data : Array.isArray(d?.list) ? d.list : []
        commentList.value = raw.map((it: any) => ({
          id: it?.id,
          question: String(it?.question || it?.content || it?.q || ''),
          answer: String(it?.answer || it?.reply || it?.ans || it?.response || '').trim(),
          createTime: String(it?.createTime || it?.addtime || it?.time || '')
        }))
      } else {
        commentList.value = []
        ElMessage.error(res?.msg || '获取反馈失败')
      }
    } catch (e: any) {
      commentList.value = []
      ElMessage.error(e?.message || '获取反馈失败')
    } finally {
      commentLoading.value = false
    }
  }

  const openComment = async (row: any) => {
    commentForm.id = row.id
    commentForm.phone = row.phone || ''
    commentForm.platform = row.platform || ''
    commentQuestion.value = ''
    commentList.value = []
    commentVisible.value = true
    await loadComments()
  }

  const submitComment = async () => {
    const q = commentQuestion.value.trim()
    if (!q) return ElMessage.warning('请填写反馈内容')
    commentSubmitting.value = true
    try {
      const res: any = await dakaApi('commentAdd', { id: commentForm.id, question: q })
      if (res?.code === 0) {
        ElMessage.success(res.msg || '已提交')
        commentQuestion.value = ''
        await loadComments()
      } else {
        ElMessage.error(res?.msg || '提交失败')
      }
    } catch (e: any) {
      ElMessage.error(e?.message || '提交失败')
    } finally {
      commentSubmitting.value = false
    }
  }

  onMounted(async () => {
    try { userInfo.value = await getUserInfo() } catch (e) { /* 静默 */ }
    loadPrices()
    loadOrders()
  })
</script>

<style scoped>
  .log-body {
    max-height: 420px;
    overflow: auto;
    white-space: pre-wrap;
    word-break: break-all;
    background: #f7f8fa;
    padding: 12px;
    border-radius: 8px;
    font-size: 12px;
  }
</style>
