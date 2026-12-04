// Copyright (C) 2017-2023 Smart code 203358507

const React = require('react');
const PropTypes = require('prop-types');
const classnames = require('classnames');
const styles = require('./styles');

// rect (phonePlayer/useVideoRect): the picture's rectangle when the shell draws the video. The
// inner element (the video library's container, where add-on subtitles are drawn) takes it, so
// subtitles sit inside the picture; the outer element stays full screen for clicks and taps.
const Video = React.forwardRef(({ className, rect, onClick, onDoubleClick }, ref) => {
    const style = rect ? { position: 'absolute', left: rect.left, top: rect.top, width: rect.width, height: rect.height } : undefined;
    return (
        <div className={classnames(className, styles['video-container'])} onClick={onClick} onDoubleClick={onDoubleClick}>
            <div ref={ref} className={styles['video']} style={style} />
        </div>
    );
});

Video.displayName = 'Video';

Video.propTypes = {
    className: PropTypes.string,
    rect: PropTypes.shape({ left: PropTypes.number, top: PropTypes.number, width: PropTypes.number, height: PropTypes.number }),
    onClick: PropTypes.func,
    onDoubleClick: PropTypes.func,
};

module.exports = Video;
