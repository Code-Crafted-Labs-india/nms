import { useState } from 'react'
import type { FormEvent } from 'react'
import { LockKeyhole, RefreshCw } from 'lucide-react'
import { ApiError, dashboardApi, type AuthSession } from '../../api'

export function Login({ onAuthenticated }: { onAuthenticated: (session:AuthSession) => void }) {
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  async function submit(event: FormEvent) {
    event.preventDefault(); setBusy(true); setError('')
    try { const session=await dashboardApi.login(username,password); setPassword(''); onAuthenticated(session) }
    catch (err) {
      if (err instanceof ApiError && err.status===401) setError('Invalid username or password.')
      else setError(err instanceof Error ? err.message : 'Unable to sign in right now.')
    }
    finally { setBusy(false) }
  }
  return <main className="grid min-h-screen place-items-center bg-[#07100f] px-6 text-slate-100">
    <div className="absolute inset-0 bg-[radial-gradient(circle_at_50%_0%,rgba(36,211,164,.12),transparent_42%)]" />
    <section className="relative w-full max-w-md rounded-2xl border border-white/10 bg-[#0c1716]/95 p-8 shadow-2xl shadow-black/40">
      <div className="mb-8 flex items-center gap-3"><img src="/ccl-logo-dark.png" alt="Code Crafted Labs" className="size-12 rounded-full object-cover"/><div><p className="text-xs font-semibold uppercase tracking-[.18em] text-[#d6ff8a]">Code Crafted Labs</p><h1 className="text-xl font-semibold">NMS operations</h1></div></div>
      <div className="mb-6 rounded-lg border border-white/8 bg-white/[.025] p-4 text-sm leading-6 text-slate-400"><div className="mb-1 flex items-center gap-2 font-medium text-slate-200"><LockKeyhole size={15} /> Restricted system</div>Authorized personnel only. Activity is subject to monitoring and audit.</div>
      <form onSubmit={submit} className="space-y-4">
        <label className="block text-xs font-semibold uppercase tracking-wider text-slate-400" htmlFor="username">Username<input id="username" autoComplete="username" required maxLength={64} value={username} onChange={e=>setUsername(e.target.value)} className="mt-2 w-full rounded-lg border border-white/10 bg-black/20 px-4 py-3 text-sm normal-case outline-none transition focus:border-emerald-400/60 focus:ring-2 focus:ring-emerald-400/10"/></label>
        <label className="block text-xs font-semibold uppercase tracking-wider text-slate-400" htmlFor="password">Password<input id="password" type="password" autoComplete="current-password" required value={password} onChange={e=>setPassword(e.target.value)} className="mt-2 w-full rounded-lg border border-white/10 bg-black/20 px-4 py-3 text-sm normal-case outline-none transition focus:border-emerald-400/60 focus:ring-2 focus:ring-emerald-400/10"/></label>
        {error && <p role="alert" className="text-sm text-rose-300">{error}</p>}
        <button disabled={busy} className="flex w-full items-center justify-center gap-2 rounded-lg bg-emerald-400 px-4 py-3 text-sm font-bold text-[#06100e] transition hover:bg-emerald-300 disabled:opacity-50">{busy ? <RefreshCw className="animate-spin" size={16} /> : <LockKeyhole size={16} />} Sign in</button>
      </form>
      <p className="mt-6 text-center text-xs text-slate-600">Passwords are verified by the NMS server and are not stored by this client.</p>
    </section>
  </main>
}
