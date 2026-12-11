# Regenerates tests/vectors/*.txt from the real Go runtime (needs Go 1.25+ for testing/synctest).
$here = $PSScriptRoot
Push-Location $here
try { & go test -run 'TestGen' -count=1 . } finally { Pop-Location }
