import { useQuery } from '@tanstack/react-query'

import { api } from '@/lib/api'

// 下拉选择用的全量数据（节点最多取 500 个）
export const useTags = () => useQuery({ queryKey: ['tags'], queryFn: api.tags.list })
export const useGroups = () => useQuery({ queryKey: ['groups'], queryFn: api.groups.list })
export const useSubscriptions = () => useQuery({ queryKey: ['subscriptions'], queryFn: api.subscriptions.list })
export const useAllNodes = () =>
  useQuery({ queryKey: ['nodes', 'all'], queryFn: () => api.nodes.list({ size: 500 }).then((p) => p.items) })
export const useSettings = () => useQuery({ queryKey: ['settings'], queryFn: api.settings.get })
