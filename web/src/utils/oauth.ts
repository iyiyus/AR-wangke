/** 聚合登录平台展示信息（与后端 login_types 配置的 key 对应） */
export interface OAuthPlatformMeta {
  key: string
  name: string
  color: string
}

export const OAUTH_PLATFORMS: OAuthPlatformMeta[] = [
  { key: 'qq', name: 'QQ', color: '#12b7f5' },
  { key: 'wx', name: '微信', color: '#07c160' },
  { key: 'sina', name: '微博', color: '#e6162d' },
  { key: 'alipay', name: '支付宝', color: '#1677ff' },
  { key: 'douyin', name: '抖音', color: '#161823' },
  { key: 'bilibili', name: '哔哩哔哩', color: '#fb7299' },
  { key: 'baidu', name: '百度', color: '#2932e1' },
  { key: 'huawei', name: '华为', color: '#cf0a2c' },
  { key: 'xiaomi', name: '小米', color: '#ff6900' },
  { key: 'dingtalk', name: '钉钉', color: '#1677ff' }
]

export function oauthPlatformMeta(key: string): OAuthPlatformMeta {
  return (
    OAUTH_PLATFORMS.find((item) => item.key === key) || {
      key,
      name: key.toUpperCase(),
      color: '#6b7280'
    }
  )
}

/** 按后端返回的 types 顺序生成展示列表 */
export function oauthPlatformList(types: string[]): OAuthPlatformMeta[] {
  return (types || []).map((key) => oauthPlatformMeta(key))
}
