import { Navigate, Route, Routes } from 'react-router-dom'
import { Shell } from './components/Shell.tsx'
import { AdminPage } from './pages/Admin.tsx'
import { LoginPage, RegisterPage } from './pages/AuthPages.tsx'
import { BoardPage } from './pages/Board.tsx'
import { HomePage } from './pages/Home.tsx'

export default function App() {
  return (
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route path="/register" element={<RegisterPage />} />
      <Route element={<Shell />}>
        <Route path="/" element={<HomePage />} />
        <Route path="/b/:boardId" element={<BoardPage />} />
        <Route path="/admin" element={<AdminPage />} />
      </Route>
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  )
}
