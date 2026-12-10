import { useId, useRef, useState } from 'react'
import { FileUp } from 'lucide-react'
import { cn } from '@/shared/lib/cn'

const MAX_DOCX_BYTES = 25 * 1024 * 1024

interface FileDropzoneProps {
  title: string
  hint?: string
  buttonLabel: string
  disabled?: boolean
  isLoading?: boolean
  externalError?: string | null
  onFileSelected: (file: File) => void
}

function validateDocxFile(file: File): string | null {
  const lower = file.name.toLowerCase()
  if (!lower.endsWith('.docx')) {
    return 'Поддерживаются только файлы формата .docx'
  }
  if (file.size === 0) {
    return 'Файл пустой'
  }
  if (file.size > MAX_DOCX_BYTES) {
    return 'Размер файла превышает лимит 25 МБ'
  }
  return null
}

export function FileDropzone({
  title,
  hint = 'Формат .docx, до 25 МБ',
  buttonLabel,
  disabled = false,
  isLoading = false,
  externalError = null,
  onFileSelected,
}: FileDropzoneProps) {
  const inputRef = useRef<HTMLInputElement>(null)
  const errorId = useId()
  const [isDragging, setIsDragging] = useState(false)
  const [validationError, setValidationError] = useState<string | null>(null)

  const displayedError = validationError ?? externalError
  const isBlocked = disabled || isLoading

  const handleFile = (file: File | undefined) => {
    if (!file || isBlocked) return
    const err = validateDocxFile(file)
    if (err) {
      setValidationError(err)
      return
    }
    setValidationError(null)
    onFileSelected(file)
  }

  return (
    <div className="space-y-2">
      <div
        onDragOver={(e) => {
          e.preventDefault()
          if (!isBlocked) setIsDragging(true)
        }}
        onDragLeave={() => setIsDragging(false)}
        onDrop={(e) => {
          e.preventDefault()
          setIsDragging(false)
          handleFile(e.dataTransfer.files[0])
        }}
        className={cn(
          'flex flex-col gap-4 rounded-lg border-2 border-dashed px-5 py-4 transition-colors sm:flex-row sm:items-center sm:justify-between',
          isBlocked
            ? 'border-[#DEE2E6] bg-[#F8F9FA] opacity-70'
            : isDragging
              ? 'border-[#2B509A] bg-[#E8EEF9]'
              : 'border-[#8EA8DB] bg-[#F4F7FC]',
        )}
      >
        <div className="flex items-start gap-3">
          <FileUp className="mt-0.5 size-5 shrink-0 text-[#2B509A]" aria-hidden="true" />
          <div>
            <p className="text-sm font-semibold text-[#212529] text-balance">{title}</p>
            <p className="text-xs text-[#6C757D] text-pretty">{hint}</p>
          </div>
        </div>

        <div className="shrink-0">
          <input
            ref={inputRef}
            type="file"
            accept=".docx,application/vnd.openxmlformats-officedocument.wordprocessingml.document"
            className="sr-only"
            disabled={isBlocked}
            aria-describedby={displayedError ? errorId : undefined}
            onChange={(e) => {
              handleFile(e.target.files?.[0])
              e.target.value = ''
            }}
          />
          <button
            type="button"
            disabled={isBlocked}
            onClick={() => inputRef.current?.click()}
            className="inline-flex h-10 items-center justify-center rounded-md bg-[#2B509A] px-4 text-sm font-semibold text-white hover:bg-[#1F3D7A] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#2B509A] disabled:cursor-not-allowed disabled:opacity-50"
          >
            {isLoading ? 'Загрузка…' : buttonLabel}
          </button>
        </div>
      </div>

      {displayedError ? (
        <p id={errorId} role="alert" className="text-xs font-medium text-[#B91C1C]">
          {displayedError}
        </p>
      ) : null}
    </div>
  )
}
