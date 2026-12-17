import { useCallback, useEffect, useState } from 'react'
import type { FormEvent } from 'react'
import { ClipboardList, Plus, RefreshCw, Save } from 'lucide-react'
import { dashboardApi, type AuditEvent, type AuthPermission, type AuthRole, type AuthUser, type RolePayload } from '../../api'
import { formatTime } from '../../utils/format'

export function AuditView() {
  const [events, setEvents] = useState<AuditEvent[]>([])
  const [page, setPage] = useState(1)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  useEffect(() => {
    let active = true
    setLoading(true); setError('')
    dashboardApi.audit(page).then(result => { if (active) setEvents(result.events) })
      .catch(() => { if (active) setError('Audit activity could not be loaded.') })
      .finally(() => { if (active) setLoading(false) })
    return () => { active = false }
  }, [page])
  return <section className="panel overflow-hidden">
    <header className="flex flex-wrap items-center justify-between gap-3 border-b border-white/7 px-5 py-5">
      <div><p className="label">Administrative activity</p><h2 className="mt-1 text-lg font-semibold text-white">Audit events</h2>
        <p className="mt-1 text-xs text-slate-500">Activity is attributed to the authenticated user account.</p></div>
      <div className="flex items-center gap-2">
        <button disabled={page<=1||loading} onClick={()=>setPage(p=>Math.max(1,p-1))} className="rounded-lg border border-white/10 px-3 py-2 text-xs disabled:opacity-40">Previous</button>
        <span className="text-xs text-slate-500">Page {page}</span>
        <button disabled={events.length<50||loading} onClick={()=>setPage(p=>p+1)} className="rounded-lg border border-white/10 px-3 py-2 text-xs disabled:opacity-40">Next</button>
      </div>
    </header>
    {error&&<p role="alert" className="m-5 rounded-lg border border-rose-400/20 bg-rose-400/5 p-3 text-sm text-rose-300">{error}</p>}
    {loading?<p className="p-8 text-sm text-slate-500">Loading audit events…</p>:<div className="overflow-x-auto">
      <table className="w-full min-w-[760px] text-left text-sm"><thead className="bg-black/10 text-[10px] uppercase tracking-wider text-slate-500"><tr>
        <th className="px-5 py-3">Time</th><th className="px-5 py-3">Actor</th><th className="px-5 py-3">Action</th><th className="px-5 py-3">Request</th><th className="px-5 py-3">Result</th>
      </tr></thead><tbody>{events.map(event=><tr key={event.id} className="border-t border-white/[.055]">
        <td className="whitespace-nowrap px-5 py-3 text-xs text-slate-500">{formatTime(event.occurred_at)}</td>
        <td className="px-5 py-3 text-xs text-slate-300">{event.actor}</td>
        <td className="px-5 py-3 text-xs text-slate-300">{event.action}</td>
        <td className="px-5 py-3 font-mono text-[11px] text-slate-500">{event.method} {event.path}</td>
        <td className="px-5 py-3"><span className={event.outcome==='success'?'text-emerald-300':'text-rose-300'}>{event.outcome} · {event.status_code}</span></td>
      </tr>)}</tbody></table>
      {!events.length&&!error&&<div className="grid place-items-center gap-3 p-12 text-sm text-slate-500"><ClipboardList size={25}/>No audit events recorded yet</div>}
    </div>}
  </section>
}

export function AccessControlView({ permissions, username }: { permissions:string[]; username:string }) {
  const canManageRoles = permissions.includes('roles.manage')
  const canManageUsers = permissions.includes('users.manage')
  const [roles, setRoles] = useState<AuthRole[]>([])
  const [users, setUsers] = useState<AuthUser[]>([])
  const [catalog, setCatalog] = useState<AuthPermission[]>([])
  const [roleID, setRoleID] = useState<number|null>(null)
  const [roleSlug, setRoleSlug] = useState('')
  const [roleDescription, setRoleDescription] = useState('')
  const [rolePermissions, setRolePermissions] = useState<string[]>([])
  const [newUsername, setNewUsername] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [newUserRole, setNewUserRole] = useState('')
  const [resetPasswords, setResetPasswords] = useState<Record<number,string>>({})
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')

  const refresh = useCallback(async () => {
    setLoading(true); setError('')
    try {
      const results = await Promise.all([
        canManageRoles ? Promise.all([dashboardApi.roles(), dashboardApi.permissions()]) : Promise.resolve(null),
        canManageUsers ? dashboardApi.users() : Promise.resolve(null),
      ])
      if (results[0]) {
        setRoles(results[0][0].roles)
        setCatalog(results[0][1].permissions)
      }
      if (results[1]) setUsers(results[1].users)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unable to load access-control data.')
    } finally { setLoading(false) }
  }, [canManageRoles, canManageUsers])

  useEffect(() => {
    const timer = window.setTimeout(() => { void refresh() }, 0)
    return () => window.clearTimeout(timer)
  }, [refresh])

  function clearRoleForm() {
    setRoleID(null); setRoleSlug(''); setRoleDescription(''); setRolePermissions([])
  }
  function editRole(role:AuthRole) {
    setRoleID(role.id); setRoleSlug(role.slug); setRoleDescription(role.description); setRolePermissions(role.permissions)
  }
  async function saveRole(event:FormEvent) {
    event.preventDefault(); setBusy(true); setError(''); setNotice('')
    const payload:RolePayload = { slug:roleSlug.trim(), description:roleDescription.trim(), permissions:rolePermissions }
    try {
      if (roleID===null) await dashboardApi.createRole(payload)
      else await dashboardApi.updateRole(roleID,payload)
      clearRoleForm(); await refresh(); setNotice('Role saved.')
    } catch (err) { setError(err instanceof Error ? err.message : 'Unable to save this role.') }
    finally { setBusy(false) }
  }
  async function deleteRole(role:AuthRole) {
    if (!window.confirm(`Delete the ${role.slug} role? Users assigned to it must be moved first.`)) return
    setBusy(true); setError(''); setNotice('')
    try { await dashboardApi.deleteRole(role.id); await refresh(); setNotice('Role deleted.') }
    catch (err) { setError(err instanceof Error ? err.message : 'Unable to delete this role.') }
    finally { setBusy(false) }
  }
  async function createUser(event:FormEvent) {
    event.preventDefault(); setBusy(true); setError(''); setNotice('')
    try {
      await dashboardApi.createUser({ username:newUsername.trim(), password:newPassword, roleId:Number(newUserRole) })
      setNewUsername(''); setNewPassword(''); setNewUserRole(''); await refresh(); setNotice('User created.')
    } catch (err) { setError(err instanceof Error ? err.message : 'Unable to create this user.') }
    finally { setBusy(false) }
  }
  async function updateUser(user:AuthUser, change:{roleId?:number;isActive?:boolean;password?:string}) {
    setBusy(true); setError(''); setNotice('')
    try {
      await dashboardApi.updateUser(user.id,change)
      if (change.password) setResetPasswords(current=>({...current,[user.id]:''}))
      await refresh(); setNotice(`Updated ${user.username}.`)
    } catch (err) { setError(err instanceof Error ? err.message : `Unable to update ${user.username}.`) }
    finally { setBusy(false) }
  }

  const field = 'rounded-lg border border-white/10 bg-[#080f0e] px-3 py-2 text-sm text-slate-200 outline-none focus:border-[#d6ff8a]/50'
  return <div className="space-y-4">
    {(error||notice)&&<div role={error?'alert':'status'} className={`rounded-lg border px-4 py-3 text-sm ${error?'border-rose-400/20 bg-rose-400/5 text-rose-300':'border-emerald-400/20 bg-emerald-400/5 text-emerald-300'}`}>{error||notice}</div>}
    {loading?<div className="panel flex items-center gap-3 p-8 text-sm text-slate-500"><RefreshCw size={15} className="animate-spin"/>Loading access controls…</div>:<>
      {canManageRoles&&<section className="panel p-5">
        <header className="mb-5"><p className="label">Authorization policy</p><h2 className="mt-1 text-lg font-semibold text-white">Roles and permissions</h2><p className="mt-1 text-xs text-slate-500">Assign only permissions from the application catalog. The built-in admin role cannot be changed or deleted.</p></header>
        <form onSubmit={saveRole} className="space-y-4 rounded-xl border border-white/8 bg-white/[.02] p-4">
          <div className="grid gap-3 sm:grid-cols-2">
            <label className="space-y-1 text-xs text-slate-400">Role key<input className={`${field} mt-1 block w-full`} required minLength={2} maxLength={32} pattern="[a-z][a-z0-9_-]+" value={roleSlug} onChange={event=>setRoleSlug(event.target.value)} placeholder="network_operator" disabled={roles.find(role=>role.id===roleID)?.isSystem}/></label>
            <label className="space-y-1 text-xs text-slate-400">Description<input className={`${field} mt-1 block w-full`} maxLength={255} value={roleDescription} onChange={event=>setRoleDescription(event.target.value)} placeholder="Can monitor and manage inventory"/></label>
          </div>
          <fieldset><legend className="mb-2 text-xs font-semibold text-slate-400">Permissions</legend><div className="grid gap-2 sm:grid-cols-2 xl:grid-cols-3">
            {catalog.map(permission=><label key={permission.code} className="flex items-start gap-2 rounded-lg border border-white/[.06] p-2 text-xs text-slate-400"><input type="checkbox" className="mt-0.5 accent-[#d6ff8a]" checked={rolePermissions.includes(permission.code)} onChange={event=>setRolePermissions(current=>event.target.checked?[...current,permission.code]:current.filter(code=>code!==permission.code))}/><span><strong className="block text-slate-300">{permission.code}</strong>{permission.description}</span></label>)}
          </div></fieldset>
          <div className="flex gap-2"><button disabled={busy} className="inline-flex items-center gap-2 rounded-lg bg-[#d6ff8a] px-3 py-2 text-xs font-bold text-[#10150b] disabled:opacity-50"><Save size={14}/>{roleID===null?'Create role':'Save role'}</button>{roleID!==null&&<button type="button" onClick={clearRoleForm} className="rounded-lg border border-white/10 px-3 py-2 text-xs text-slate-400">Cancel</button>}</div>
        </form>
        <div className="mt-4 divide-y divide-white/[.06]">
          {roles.map(role=><article key={role.id} className="flex flex-wrap items-center gap-3 py-3">
            <div className="min-w-0 flex-1"><strong className="text-sm text-slate-200">{role.slug}</strong>{role.isSystem&&<span className="ml-2 rounded bg-[#d6ff8a]/10 px-2 py-0.5 text-[10px] text-[#d6ff8a]">system</span>}<p className="mt-1 text-xs text-slate-500">{role.description||'No description'} · {role.permissions.length} permissions</p></div>
            {!role.isSystem&&<><button type="button" onClick={()=>editRole(role)} className="rounded-lg border border-white/10 px-3 py-2 text-xs text-slate-400 hover:text-white">Edit</button><button type="button" disabled={busy} onClick={()=>deleteRole(role)} className="rounded-lg border border-rose-400/20 px-3 py-2 text-xs text-rose-300 disabled:opacity-50">Delete</button></>}
          </article>)}
          {!roles.length&&<p className="py-4 text-sm text-slate-500">No roles returned.</p>}
        </div>
      </section>}
      {canManageUsers&&<section className="panel p-5">
        <header className="mb-5"><p className="label">Account lifecycle</p><h2 className="mt-1 text-lg font-semibold text-white">Users</h2><p className="mt-1 text-xs text-slate-500">Deactivating or changing a user’s role invalidates their current session.</p></header>
        {canManageRoles&&<form onSubmit={createUser} className="mb-5 grid gap-3 rounded-xl border border-white/8 bg-white/[.02] p-4 sm:grid-cols-2 xl:grid-cols-4">
          <input className={field} required minLength={3} maxLength={64} pattern="[a-z0-9][a-z0-9_.-]+" value={newUsername} onChange={event=>setNewUsername(event.target.value)} placeholder="Username"/>
          <input className={field} required type="password" autoComplete="new-password" minLength={12} maxLength={128} value={newPassword} onChange={event=>setNewPassword(event.target.value)} placeholder="Initial password"/>
          <select className={field} required value={newUserRole} onChange={event=>setNewUserRole(event.target.value)}><option value="" disabled>Select role</option>{roles.map(role=><option key={role.id} value={role.id}>{role.slug}</option>)}</select>
          <button disabled={busy||!roles.length} className="inline-flex items-center justify-center gap-2 rounded-lg bg-[#d6ff8a] px-3 py-2 text-xs font-bold text-[#10150b] disabled:opacity-50"><Plus size={14}/>Create user</button>
        </form>}
        {canManageUsers&&!canManageRoles&&<p className="mb-4 text-xs text-amber-300">Role selection requires the roles.manage permission.</p>}
        <div className="overflow-x-auto"><table className="w-full min-w-[760px] text-left text-sm"><thead className="text-[10px] uppercase tracking-wider text-slate-500"><tr><th className="px-3 py-2">Username</th><th className="px-3 py-2">Role</th><th className="px-3 py-2">State</th><th className="px-3 py-2">Reset password</th></tr></thead><tbody>
          {users.map(user=>{const isSelf=user.username===username;return <tr key={user.id} className="border-t border-white/[.06]">
            <td className="px-3 py-3 text-slate-200">{user.username}{isSelf&&<span className="ml-2 text-[10px] text-slate-500">you</span>}</td>
            <td className="px-3 py-3"><select className={field} value={user.roleId} disabled={busy||isSelf||!canManageRoles} onChange={event=>updateUser(user,{roleId:Number(event.target.value)})}>{roles.map(role=><option key={role.id} value={role.id}>{role.slug}</option>)}</select></td>
            <td className="px-3 py-3"><label className="flex items-center gap-2 text-xs text-slate-400"><input type="checkbox" checked={user.isActive} disabled={busy||isSelf} onChange={event=>updateUser(user,{isActive:event.target.checked})} className="accent-[#d6ff8a]"/>Active</label></td>
            <td className="px-3 py-3"><div className="flex gap-2"><input className={`${field} min-w-0 flex-1`} type="password" autoComplete="new-password" minLength={12} maxLength={128} disabled={busy} value={resetPasswords[user.id]??''} onChange={event=>setResetPasswords(current=>({...current,[user.id]:event.target.value}))} placeholder="New password"/><button type="button" disabled={busy||(resetPasswords[user.id]??'').length<12} onClick={()=>updateUser(user,{password:resetPasswords[user.id]})} className="rounded-lg border border-white/10 px-3 text-xs text-slate-300 disabled:opacity-40">Reset</button></div></td>
          </tr>})}
          {!users.length&&<tr><td colSpan={4} className="px-3 py-6 text-center text-sm text-slate-500">No user accounts found.</td></tr>}
        </tbody></table></div>
      </section>}
    </>}
  </div>
}
