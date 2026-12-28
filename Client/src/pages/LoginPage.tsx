import { Navigate } from 'react-router-dom'
import { Button } from '../components/ui/Button'
import { CollegeLogo, SiteLogo } from '../components/ui/Logos'
import { useAuth } from '../features/auth/AuthContext'
import { roleLanding } from '../routes/navigation'

function GoogleMark() {
  return (
    <svg className="h-4 w-4" viewBox="0 0 48 48" aria-hidden="true">
      <path fill="#4285F4" d="M45.1 24.5c0-1.6-.1-3.1-.4-4.5H24v8.5h11.8c-.5 2.7-2.1 5-4.4 6.6v5.5h7.1c4.2-3.8 6.6-9.5 6.6-16.1z" />
      <path fill="#34A853" d="M24 46c6 0 11-2 14.5-5.4l-7.1-5.5c-2 1.3-4.5 2.1-7.4 2.1-5.7 0-10.6-3.9-12.3-9.1H4.5v5.7C8.1 41.1 15.4 46 24 46z" />
      <path fill="#FBBC05" d="M11.7 28.1c-.4-1.3-.7-2.7-.7-4.1s.3-2.8.7-4.1v-5.7H4.5C2.9 17.3 2 20.5 2 24s.9 6.7 2.5 9.8l7.2-5.7z" />
      <path fill="#EA4335" d="M24 10.4c3.2 0 6.1 1.1 8.4 3.3l6.3-6.3C34.9 3.9 29.9 2 24 2 15.4 2 8.1 6.9 4.5 14.2l7.2 5.7c1.7-5.2 6.6-9.5 12.3-9.5z" />
    </svg>
  )
}

export function LoginPage() {
  const { user, loading, error, signIn } = useAuth()

  if (user) return <Navigate to={roleLanding[user.role]} replace />

  return (
    <main className="flex min-h-screen flex-col items-center justify-center bg-app px-5 py-10">
      <div className="w-full max-w-md rounded-xl border border-border bg-white p-6 shadow-sm sm:p-8">
        <div className="flex items-center justify-between gap-4 border-b border-border pb-6">
          <div className="flex items-center gap-3">
            <SiteLogo className="h-16 w-16" />
            <div>
              <div className="text-lg font-semibold tracking-tight text-strong">CyberSpace</div>
              <div className="text-xs text-secondary">College security lab</div>
            </div>
          </div>
          <CollegeLogo className="h-16" />
        </div>

        <h1 className="mt-6 text-2xl font-semibold tracking-tight text-strong">Welcome back</h1>
        <p className="mt-2 text-sm leading-6 text-secondary">
          Sign in with your college Google account to reach your learning workspace.
        </p>

        {error && (
          <p className="mt-5 rounded-lg bg-red-50 px-3 py-2 text-sm font-medium text-danger" role="alert">
            {error}
          </p>
        )}

        <Button
          type="button"
          variant="secondary"
          onClick={signIn}
          disabled={loading}
          className="mt-7 w-full"
        >
          <GoogleMark />
          Continue with Google
        </Button>

        <p className="mt-6 border-t border-border pt-5 text-xs leading-5 text-secondary">
          Access is limited to accounts on your college's Google Workspace
          domain. Your account must already be registered by an
          administrator before you can sign in.
        </p>
      </div>
      <p className="mt-6 max-w-md text-center text-xs leading-5 text-secondary">
        Assessments run on live targets in the college lab network. Attack only the targets assigned to you, and only
        during your assessment.
      </p>
    </main>
  )
}
