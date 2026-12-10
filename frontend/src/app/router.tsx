import { Navigate, Route, Routes } from 'react-router-dom'
import { getHomeRouteForRole, useAuthState } from '@/app/auth/AuthContext'
import { ProtectedRoute } from '@/app/ProtectedRoute'
import { AdminDashboardPage } from '@/pages/admin/AdminDashboardPage'
import { LoginPage } from '@/pages/LoginPage'
import { DraftCheckPage } from '@/pages/student/DraftCheckPage'
import { SubmissionPage } from '@/pages/student/SubmissionPage'
import { TeacherSubmissionsPage } from '@/pages/teacher/TeacherSubmissionsPage'

function RootRedirect() {
  const { user, isBootstrapping } = useAuthState()
  if (isBootstrapping) {
    return (
      <div className="flex min-h-dvh items-center justify-center bg-[#F8F9FA] text-sm text-[#6C757D]">
        Загрузка…
      </div>
    )
  }
  if (!user) {
    return <Navigate to="/login" replace />
  }
  return <Navigate to={getHomeRouteForRole(user.role)} replace />
}

export function AppRouter() {
  return (
    <Routes>
      <Route path="/login" element={<LoginPage />} />

      <Route element={<ProtectedRoute allowedRoles={['student']} />}>
        <Route path="/student/draft" element={<DraftCheckPage />} />
        <Route path="/student/submission" element={<SubmissionPage />} />
      </Route>

      <Route element={<ProtectedRoute allowedRoles={['teacher']} />}>
        <Route path="/teacher/submissions" element={<TeacherSubmissionsPage />} />
        <Route path="/teacher/submissions/:submissionId" element={<TeacherSubmissionsPage />} />
      </Route>

      <Route element={<ProtectedRoute allowedRoles={['admin']} />}>
        <Route path="/admin/stats" element={<AdminDashboardPage />} />
      </Route>

      <Route path="/" element={<RootRedirect />} />
      <Route path="*" element={<RootRedirect />} />
    </Routes>
  )
}
