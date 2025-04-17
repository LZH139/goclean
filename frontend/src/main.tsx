// src/main.tsx
import React from 'react'
import ReactDOM from 'react-dom/client'
import {BrowserRouter, Routes, Route} from 'react-router-dom'
import './index.css'
import Overview from './pages/Overview/Overview'
import CleanIdentical from './pages/Clean/SameFiles.tsx'
import SimilarImagePage from './pages/Clean/SimilarImages.tsx'
import LargeFilesPage from './pages/Clean/LargeFiles.tsx'
import FilesPage from './pages/Clean/Files.tsx'

ReactDOM.createRoot(document.getElementById('root')!).render(
    <React.StrictMode>
        <BrowserRouter>
            <Routes>
                <Route path="/" element={<Overview/>}/>
                <Route path="/clean-same" element={<CleanIdentical/>}/>
                <Route path="/clean-similar" element={<SimilarImagePage/>}/>
                <Route path="/clean-large" element={<LargeFilesPage/>}/>
                <Route path="/files" element={<FilesPage/>}/>
            </Routes>
        </BrowserRouter>
    </React.StrictMode>,
)
