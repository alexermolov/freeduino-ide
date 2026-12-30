import { Search } from 'lucide-react'

interface SearchRowProps {
  value: string
  placeholder: string
  onChange: (value: string) => void
  onSearch: () => void
}

// SearchRow is the shared search input + "Find" button used by the boards and
// library manager panels.
export default function SearchRow({ value, placeholder, onChange, onSearch }: SearchRowProps) {
  return (
    <div className="search-row">
      <Search size={14} />
      <input
        placeholder={placeholder}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter') onSearch()
        }}
      />
      <button className="btn small" onClick={onSearch}>
        Find
      </button>
    </div>
  )
}
