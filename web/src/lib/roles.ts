import { useSession } from '~/composables/useSession'

/**
 * The roles that hold a permission, the lowest first: the views read them to tell a person which roles can do what theirs
 * cannot. They come from the platform's own table, which `GET /v1/config` lists, so that no copy of it is kept here; none
 * for a permission no role holds, and none before the config is loaded.
 */
export function rolesWith(permission: string): string[] {
  return (useSession().config.value?.roles ?? [])
    .filter(role => role.permissions.includes(permission))
    .map(role => role.name)
}
