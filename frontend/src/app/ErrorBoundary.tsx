import { Component, type ErrorInfo, type ReactNode } from 'react'

interface Props {
  children: ReactNode
}

interface State {
  hasError: boolean
}

export class ErrorBoundary extends Component<Props, State> {
  state: State = { hasError: false }

  static getDerivedStateFromError(): State {
    return { hasError: true }
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error('Unhandled UI error:', error, info)
  }

  render() {
    if (this.state.hasError) {
      return (
        <div className="flex min-h-dvh items-center justify-center bg-[#F8F9FA] p-6">
          <div className="w-full max-w-md space-y-4 rounded-md border border-[#DEE2E6] bg-white p-6">
            <h1 className="text-lg font-bold text-[#212529]">Произошла ошибка интерфейса</h1>
            <p className="text-sm text-[#6C757D] text-pretty">
              Попробуйте обновить страницу. Ваши сохранённые работы и отчёты не пострадали.
            </p>
            <button
              type="button"
              onClick={() => window.location.reload()}
              className="inline-flex h-9 items-center rounded bg-[#2B509A] px-4 text-sm font-semibold text-white hover:bg-[#1F3D7A]"
            >
              Обновить страницу
            </button>
          </div>
        </div>
      )
    }
    return this.props.children
  }
}
