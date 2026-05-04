import { useState, useEffect } from 'react'
import { useNavigate } from 'react-router-dom'
import { Eye, EyeOff, ArrowRight } from 'lucide-react'
import { useAuth } from '../contexts/AuthContext'
import { useLanguage } from '../contexts/LanguageContext'
import { OnboardingModeSelector } from '../components/auth/OnboardingModeSelector'

export function LandingPage() {
  const navigate = useNavigate()
  const { user, login } = useAuth()
  const { language, setLanguage } = useLanguage()

  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [showPassword, setShowPassword] = useState(false)
  const [mode, setMode] = useState<'beginner' | 'advanced'>('advanced')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  // If already logged in, redirect to traders
  useEffect(() => {
    if (user) {
      navigate('/traders', { replace: true })
    }
  }, [user, navigate])

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setError('')
    setLoading(true)
    try {
      await login(email, password, mode)
      navigate(mode === 'beginner' ? '/welcome' : '/traders', { replace: true })
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Login failed')
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="min-h-screen flex items-center justify-center p-4 relative overflow-hidden">
      {/* Liquid Glass background layers */}
      <div className="fixed inset-0 bg-nofx-bg" />
      <div className="fixed inset-0 bg-gradient-to-br from-[rgba(240,185,11,0.03)] via-transparent to-[rgba(0,240,255,0.0روح)]" />
      <div className="fixed top-[-30%] left-[-10%] w-[600px] h-[600px] rounded-full bg-[radial-gradient(circle,rgba(240,185,11,0.06)_0%,transparent_70%)] blur-[100px]" />
      <div className="fixed bottom-[-20%] right-[-10%] w-[500px] h-[500px] rounded-full bg-[radial-gradient(circle,rgba(0,240,255,0.04)_0%,transparent_70%)] blur-[100px]" />

      {/* Liquid Glass login card */}
      <div className="relative z-10 w-full max-w-md">
        {/* Glass container */}
        <div className="liquid-glass-card p-8 rounded-3xl">
          {/* Logo */}
          <div className="text-center mb-8">
            <div className="inline-flex items-center justify-center w-14 h-14 rounded-2xl bg-gradient-to-br from-nofx-gold/20 to-nofx-gold/5 backdrop-blur-xl border border-white/10 mb-4 shadow-lg shadow-nofx-gold/10">
              <span className="text-2xl font-bold text-nofx-gold">N</span>
            </div>
            <h1 className="text-2xl font-semibold text-white/90 tracking-tight">NOFX</h1>
            <p className="text-sm text-white/40 mt-1">AI-Powered Trading System</p>
          </div>

          {/* Language switcher */}
          <div className="flex justify-center gap-1 mb-6">
            {[
              { code: 'zh', label: '中' },
              { code: 'en', label: 'EN' }
            ].map((lang) => (
              <button
                key={lang.code}
                onClick={() => setLanguage(lang.code as 'zh' | 'en')}
                className={`px-3 py-1 rounded-lg text-xs font-medium transition-all duration-200 ${
                  language === lang.code
                    ? 'bg-white/10 text-white shadow-sm'
                    : 'text-white/30 hover:text-white/50'
                }`}
              >
                {lang.label}
              </button>
            ))}
          </div>

          {/* Login form */}
          <form onSubmit={handleSubmit} className="space-y-5">
            {/* Email */}
            <div>
              <label className="block text-sm font-medium text-white/60 mb-2">
                {language === 'zh' ? '邮箱' : 'Email'}
              </label>
              <input
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder={language === 'zh' ? '输入邮箱地址' : 'Enter your email'}
                className="liquid-glass-input w-full"
                autoComplete="email"
                required
              />
            </div>

            {/* Password */}
            <div>
              <label className="block text-sm font-medium text-white/60 mb-2">
                {language === 'zh' ? '密码' : 'Password'}
              </label>
              <div className="relative">
                <input
                  type={showPassword ? 'text' : 'password'}
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder={language === 'zh' ? '输入密码' : 'Enter your password'}
                  className="liquid-glass-input w-full pr-10"
                  autoComplete="current-password"
                  required
                />
                <button
                  type="button"
                  onClick={() => setShowPassword(!showPassword)}
                  className="absolute right-3 top-1/2 -translate-y-1/2 text-white/30 hover:text-white/60 transition-colors"
                >
                  {showPassword ? <EyeOff size={16} /> : <Eye size={16} />}
                </button>
              </div>
              <div className="flex justify-end mt-1.5">
                <button
                  type="button"
                  onClick={() => navigate('/reset-password')}
                  className="text-xs text-nofx-gold/70 hover:text-nofx-gold transition-colors"
                >
                  {language === 'zh' ? '忘记密码？' : 'Forgot password?'}
                </button>
              </div>
            </div>

            {/* Mode selector */}
            <OnboardingModeSelector language={language} mode={mode} onChange={setMode} />

            {/* Error display */}
            {error && (
              <div className="p-3 rounded-xl bg-nofx-danger/10 border border-nofx-danger/20 backdrop-blur-sm">
                <p className="text-sm text-nofx-danger">{error}</p>
              </div>
            )}

            {/* Submit button */}
            <button
              type="submit"
              disabled={loading || !email || !password}
              className="liquid-glass-button w-full group"
            >
              <span className="flex items-center justify-center gap-2">
                {loading ? (
                  <span className="w-4 h-4 border-2 border-current border-t-transparent rounded-full animate-spin" />
                ) : (
                  <>
                    {language === 'zh' ? '登录' : 'Sign In'}
                    <ArrowRight size={16} className="transition-transform group-hover:translate-x-1" />
                  </>
                )}
              </span>
            </button>
          </form>

          {/* Register link */}
          <div className="mt-6 pt-5 border-t border-white/5 text-center">
            <p className="text-sm text-white/40">
              {language === 'zh' ? '还没有账号？' : " Don't have an account?"}{' '}
              <button
                onClick={() => navigate('/register')}
                className="text-nofx-gold/80 hover:text-nofx-gold font-medium transition-colors"
              >
                {language === 'zh' ? '注册' : 'Register'}
              </button>
            </p>
          </div>
        </div>

        {/* Footer */}
        <p className="text-center text-xs text-white/20 mt-8">
          {language === 'zh'
            ? 'NOFX — 开源 AI 量化交易系统'
            : 'NOFX — Open Source AI Trading System'}
        </p>
      </div>
    </div>
  )
}
