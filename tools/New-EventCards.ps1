# SPDX-License-Identifier: GPL-3.0-only
# Render the local, noncommercial event notices with standard Windows fonts.
param([switch] $RecruitOnly, [string] $JetRoot = (Join-Path $PSScriptRoot '../../blustone-resources/jet'))
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
$output = Join-Path $PSScriptRoot '../.local/reference'
function New-FixtureEventCard([string] $Id, [string] $Kicker, [string] $Title, [string] $Line, [string] $Base, [string] $Tint, [string] $Figure) {
    # EVENT centers artwork in a 600 x 600 row. The client adds 10 units between rows.
    $recruit = $Id.StartsWith('recruit-')
    if ($RecruitOnly -and !$recruit) { return }
    if ($recruit) { $Id += "-v4" }
    $width, $height = if ($recruit) { 600, 600 } else { 640, 280 }
    $bitmap = [Drawing.Bitmap]::new($width, $height)
    $g = [Drawing.Graphics]::FromImage($bitmap)
    $g.SmoothingMode = 'AntiAlias'
    if ($recruit) {
        $corners = [Drawing.Drawing2D.GraphicsPath]::new()
        try {
            $corners.AddArc(0,0,12,12,180,90)
            $corners.AddArc(588,0,12,12,270,90)
            $corners.AddArc(588,588,12,12,0,90)
            $corners.AddArc(0,588,12,12,90,90)
            $corners.CloseFigure()
            $g.SetClip($corners)
        } finally { $corners.Dispose() }
    }
    $g.TextRenderingHint = 'AntiAliasGridFit'
    $background = [Drawing.Drawing2D.LinearGradientBrush]::new(
        [Drawing.Rectangle]::new(0,0,$width,$height), [Drawing.ColorTranslator]::FromHtml($Base),
        [Drawing.ColorTranslator]::FromHtml($Tint), 15.0)
    $g.FillRectangle($background, 0,0,$width,$height)
    $glow = [Drawing.SolidBrush]::new([Drawing.Color]::FromArgb(27,255,255,255))
    $gold = [Drawing.SolidBrush]::new([Drawing.ColorTranslator]::FromHtml('#ffdf94'))
    $heading = [Drawing.Font]::new('Segoe UI', 34, [Drawing.FontStyle]::Bold, [Drawing.GraphicsUnit]::Pixel)
    $caption = [Drawing.Font]::new('Segoe UI', 22, [Drawing.FontStyle]::Regular, [Drawing.GraphicsUnit]::Pixel)
    $tag = [Drawing.Font]::new('Segoe UI', 18, [Drawing.FontStyle]::Bold, [Drawing.GraphicsUnit]::Pixel)
    try {
        if ($recruit -and $Line) {
            # Keep the stock illustration at its original aspect ratio and
            # anchor the top so only the lower edge under the controls clips.
            $asset = Get-ChildItem -Path (Join-Path $JetRoot "$Line/graphics/0002_*.s2.png") -File -ErrorAction SilentlyContinue
            if ($asset) {
                $art = [Drawing.Image]::FromFile($asset.FullName)
                try {
                    if ($art.Width -lt 600 -or $art.Height -lt 600) { throw "Undersized recruitment sprite $Line" }
                    $g.DrawImageUnscaled($art, [int]((600-$art.Width)/2), 0)
                } finally { $art.Dispose() }
                $bitmap.Save((Join-Path $output "$Id.png"),[Drawing.Imaging.ImageFormat]::Png)
                return
            }
            Write-Warning "Missing $Line export. Using themed background for $Id."
        }
        if ($recruit) {
            $numberFont = [Drawing.Font]::new('Segoe UI', 68, [Drawing.FontStyle]::Bold, [Drawing.GraphicsUnit]::Pixel)
            $format = [Drawing.StringFormat]::new()
            $format.Alignment = [Drawing.StringAlignment]::Center
            $ring = [Drawing.Pen]::new([Drawing.Color]::FromArgb(125,255,223,148), 2)
            try {
                # The client supplies the title, countdown and draw controls.
                $glow.Color = [Drawing.Color]::FromArgb(28,12,7,29)
                foreach ($r in @(390,315,242,165,126,106)) {
                    $g.FillEllipse($glow,301-$r,270-$r,2*$r,2*$r)
                }
                $g.DrawEllipse($ring,195,164,212,212)
                foreach ($x in @(105,497)) {
                    $g.FillPolygon($gold,[Drawing.Point[]]@(
                        [Drawing.Point]::new($x,248), [Drawing.Point]::new(($x+5),265),
                        [Drawing.Point]::new(($x+19),270), [Drawing.Point]::new(($x+5),275),
                        [Drawing.Point]::new($x,292), [Drawing.Point]::new(($x-5),275),
                        [Drawing.Point]::new(($x-19),270), [Drawing.Point]::new(($x-5),265)
                    ))
                }
                $g.DrawString($Figure,$numberFont,[Drawing.Brushes]::White,301,215,$format)
                $g.DrawString('300 MANDA',$tag,$gold,301,301,$format)
            } finally {
                foreach ($obj in @($numberFont,$format,$ring)) { $obj.Dispose() }
            }
        } else {
            foreach ($r in @(175,135,98,69)) { $g.FillEllipse($glow,527-$r,140-$r,2*$r,2*$r) }
            $g.FillRectangle($gold, 32,45,51,5)
            $g.DrawString($Kicker,$tag,$gold,28,63)
            $g.DrawString($Title,$heading,[Drawing.Brushes]::White,26,89)
            $g.DrawString($Line,$caption,[Drawing.Brushes]::White,28,165)
            $size = $g.MeasureString($Figure,$heading)
            $g.DrawString($Figure,$heading,[Drawing.Brushes]::White,[single](527-$size.Width/2),[single](150-$size.Height/2))
        }
        $bitmap.Save((Join-Path $output "$Id.png"),[Drawing.Imaging.ImageFormat]::Png)
    } finally {
        foreach ($obj in @($heading,$caption,$tag,$background,$glow,$gold,$g,$bitmap)) {$obj.Dispose()}
    }
}
New-FixtureEventCard 'supply' 'DAILY SIGN-IN' 'Captain supplies' 'Collect today''s sign-in bonus.' '#123357' '#098a98' 'DAY'
New-FixtureEventCard 'blitz' 'GUILD BAR' 'Blitz registration' 'Confirm your team in the Guild Bar.' '#251b56' '#9c405f' '10+'
New-FixtureEventCard 'stars' 'AIRPORT' 'Midgard Snowfields' 'Earn stars to unlock three chests.' '#133451' '#496bbc' '30★'
New-FixtureEventCard 'recruit-christmas' 'RECRUIT' 'Christmas' '' '#104039' '#ad2548' '10+1'
New-FixtureEventCard 'recruit-valentine' 'RECRUIT' 'Valentine''s Day' '' '#6a1841' '#e24568' '10+1'
New-FixtureEventCard 'recruit-summer' 'RECRUIT' 'Summer' '' '#125185' '#00a3bf' '10+1'
New-FixtureEventCard 'recruit-halloween' 'RECRUIT' 'Halloween' '' '#321945' '#bf5521' '10+1'
New-FixtureEventCard 'recruit-new-year' 'RECRUIT' 'New Year' '' '#701433' '#c99730' '10+1'

New-FixtureEventCard 'recruit-spring' 'RECRUIT' 'Spring' 'E_SPRING' '#206860' '#c4647b' '10+1'
New-FixtureEventCard 'recruit-attack' 'RECRUIT' 'Attack' 'E_JOB_ATT' '#153052' '#176ac9' '10+1'
New-FixtureEventCard 'recruit-defense' 'RECRUIT' 'Defense' 'E_JOB_DEF' '#233e63' '#14888b' '10+1'
New-FixtureEventCard 'recruit-gunner' 'RECRUIT' 'Gunner' 'E_JOB_GUN' '#5a235b' '#a15171' '10+1'
New-FixtureEventCard 'recruit-support' 'RECRUIT' 'Support' 'E_JOB_SUP' '#1c4352' '#4a9754' '10+1'
