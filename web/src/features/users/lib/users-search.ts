import z from 'zod'

/**
 * Search state shared by the organization workspace. The department and team
 * arrays drive the organization tree selection; the rest is table state.
 */
export const usersSearchSchema = z.object({
  page: z.number().optional().catch(1),
  pageSize: z.number().optional().catch(undefined),
  filter: z.string().optional().catch(''),
  status: z
    .array(z.enum(['-1', '1', '2']))
    .optional()
    .catch([]),
  role: z
    .array(z.enum(['1', '10', '100']))
    .optional()
    .catch([]),
  department: z.array(z.string()).optional().catch([]),
  team: z.array(z.string()).optional().catch([]),
})

export type UsersSearch = z.infer<typeof usersSearchSchema>
