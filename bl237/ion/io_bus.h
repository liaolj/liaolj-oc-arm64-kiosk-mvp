
#ifndef __IO_BUS_H__
#define __IO_BUS_H__

#include <termios.h>



#define  rs485_dev  "/dev/ttyS5"
#define  serial_dev  "/dev/ttyS2"


// #define MODBUS_TEST
#ifndef MAX
#define MAX(a, b) (((a) > (b)) ? (a) : (b))
#define MIN(a, b) (((a) < (b)) ? (a) : (b))
#endif

#define DATA_BUF_SIZE 1024
#define CHAR_NUM_DELAY 20
#define MAX_NODE_NUM 33
#define MAX_IO_NUM 32
#define SUB_IO_NUM 4

#define MSG_MAX_LEN 128
#define MAX_DATA_NUM 32
#define LOAD_DATA_LEN 128

#define HOST_LENGTH 128
#define SERVICE_LENGTH 32

#define MODBUS_TCP_HEAD_LEN 6

#define HTBT_TIMEOUT 30

#define COUNT_READ_NUM 12
#define DELAY_COUNT 10


#define COM_MAX 4

#define MODBUS_POOL_BUFF (8 * 1024)

#define ALARM_NONE 0
#define ALARM_ON 1
#define ALARM_OFF 2

#define STATUS_NONE 0
#define STATUS_OK 1
#define STATUS_ERR 2

#if 0
#define AIN_VOL5 1
#define AIN_VOL10 2
#define AIN_mA020 3
#define AIN_mA420 4
#define RTD_PT100 5
#define RTD_PT102 6
#define AIN_VOL1010 7
#endif

#define AIN_CHAN_MAX 8

#define IO_FIRMWARE "/usr/sbin/io_main.bin"
#define LD_UPGRADE "/usr/sbin/ld_update.bin"
// #define CALIB_FILE                 "/etc/config/calibrate"
#define IO_CFG_FILE "/etc/ain.conf"
#define WRITE_FILE "/etc/config/io_save"

#define QUE_LEN 256

#define CFG_WAIT 1
#define CFG_DOWN 2
#define CFG_RSP 3

#define CALIB_MAX 10
#define FILT_NUM 20
#define CALIB_USED 0x5a

enum dev_type
{
    DEV_DO = 1,
    DEV_DI = 2,
    DEV_AO = 3,
    DEV_AI = 4,
    DEV_COUNT = 5,
    DEV_RS485 = 6,
    DEV_RS232_T = 7,
    DEV_RTD = 8,
    DEV_FUNC = 9,
    DEV_DIO = 10,
    // DEV_TC = 11,
    // DEV_PWM = 12,
    DEV_TYPE_MAX
};

enum ai_channel_type
{
    MODE_CUR_S = 1, /*4-2-mA,0-20mA*/
    MODE_CUR_D,     /*4-2-mA,0-20mA*/
    MODE_VOL_S0,    /*0-10V,0-5V*/
    MODE_VOL_D0,    /*0-10V,0-5V*/
    MODE_VOL_S1,    /*-10-10V,-5-5V*/
    MODE_VOL_D1,    /*-10-10V,-5-5V*/
    MODE_MAX
};

enum func_channel_type
{
    HSC_PNP = 1,
    HSC_NPN,
    HSC_DIFF,
    FUNC_SSI,
    HSC_PWM,
    FUNC_MAX
};

enum d1_channel_type
{
    DI_2_PNP = 1,
    DI_2_NPN,
    DI_3_PNP,
    DI_3_NPN,
    DI_MAX
};

enum do_channel_type
{
    DO_PNP = 1,
    DO_NPN,
    DO_Thyristor,
    DO_RELAY,
    DO_MAX
};

enum mode_type
{
    AIN_VOL5 = 1,
    AIN_VOL10,
    AIN_mA020,
    AIN_mA420,
    RTD_PT100,
    RTD_PT100_4,
    AIN_VOL1010,
    AIN_VOL55,
    RTD_PT1000_4,
    RTD_PT1000,
    RTD_NI120,
    RTD_RM,
    RTD_VM,
    RTD_TC_J,
    RTD_TC_K,
    RTD_TC_E,
    RTD_TC_T,
    RTD_TC_S,
    RTD_TC_R,
    RTD_TC_B,
    RTD_TC_N,
    RTD_TC_C,
    MODE_TYPE_MAX
};

enum pt_type
{
    PT_100 = 1,
    PT_1000,
    PT_100_4,
    PT_1000_4,
    PT_NI120,
    PT_RM,
    PT_VM,
    PT_TC,
    PT_MAX
};

enum count_chan_type
{
    COUNT_DI = 1,
    COUNT_PWM,
    COUNT_MAX,
};

enum mix_type
{
    DI16_DO16 = 1,
    AI4CUR_AO4CUR,
    AI4VOL_AO4VOL,
    AI4CUR_AO4VOL,
    AI4VOL_AO4CUR,
    RTD4_TC4,
    MIX_TYPE_MAX
};

enum io_status
{
    STATUS_INIT = 0,
    STATUS_REGISTERED = 1,
    STATUS_WORK = 2,
    STATUS_MAX
};

enum cmd_addr
{
    CMD_ADDR_DATA = 0x0000,
    CMD_ADDR_INFO = 0x1000,
    CMD_ADDR_CFG = 0x2000,
    CMD_ADDR_BOOT = 0x3000,
    CMD_ADDR_APP = 0x4000,
    CMD_ADDR_RESET = 0x5000,
    CMD_ADDR_SLOT = 0x6000,
    CMD_CALIB_SAVE = 0x7000,
    CMD_CALIB_READ = 0x8000,
    CMD_ADDR_MAX
};

enum bin_file
{
    BIN_FILE_LD = 1,
    BIN_FILE_AP,
    BIN_FILE_MAX,
};

enum ALARM_TYPE
{
    ALARM_LOST_HTBT = 1,
    ALARM_24V_LOST = 2,
    ALARM_MAX,
};

enum CMD_TYPE
{
    CMD_REG = 1,
    CMD_START = 2,
    CMD_OPCUA = 3,
    CMD_MAX,
};

typedef struct bus_que_data
{
    void *data;
    int data_len;
} bus_que_data_t;

typedef struct bus_queue
{
    int rd_ptr;
    int wt_ptr;
    int que_len;
    bus_que_data_t queue[QUE_LEN];
} bus_queue_t;

typedef struct bus_port_config
{
    int sock;
    char device[64];
    int baudrate;
    uint8_t databits;
    uint8_t stopbits;
    char parity;
    struct termios old_tios;

    // struct sbuf snd_buf;
    // struct sbuf rcv_buf;

    int char_delay;
    bool send_timer_running;
    // sel_timer_t *send_timer;
    // sel_timer_t *htbt_timer;
    // sel_timer_t *encrypt_timer;
    // sel_timer_t *start_timer;
    int load_len;
    int start_delay;
    uint8_t load_ret;

    bus_queue_t load_que;
    bus_queue_t block_que;
    uint8_t pn_cfg;
    uint8_t io_ver;
} bus_port_config_t;

typedef struct calib_cfg
{
    float calib_x;
    float calib_y;
    float calib_k;
    float calib_b;
    uint8_t used;
    uint8_t resver[3];
} calib_cfg_t;

typedef struct aio_cfg
{
    int mode;
    int filter;
    float min;
    float max;
    float offset;
    int cali_falg;
    int count;
} aio_cfg_t;

typedef struct aio_calib_pack
{
    calib_cfg_t calib[CALIB_MAX + 1];
} aio_calib_pack_t;

typedef struct aio_cfg_pack
{
    aio_cfg_t aio_cfg_data[AIN_CHAN_MAX];
    aio_calib_pack_t calib_pack[AIN_CHAN_MAX];
} aio_cfg_pack_t;

typedef struct hsc_pwm_cfg
{
    uint8_t edge[4];
    uint32_t freq;
    uint8_t phase[8];
} hsc_pwm_cfg_t;

typedef struct tc_cfg
{
    uint8_t mode;
    uint8_t cj_offset;
    uint16_t cj_reg;
} tc_cfg_t;

typedef struct ssi_cfg
{
    uint32_t clock_hz;
    uint16_t period;
    uint8_t frame_len;
    uint8_t val_len;
    uint8_t gray;
    uint8_t resvd;
} ssi_cfg_t;

typedef struct sub_io_info
{
    uint8_t io_type;
    uint8_t io_num;
    uint8_t chan_mode;
} sub_io_info_t;

typedef struct node_reg_info
{
    uint32_t io_type : 8;
    uint32_t chan_mode : 8;
    uint32_t sub_num : 4;
    uint32_t hw_ver : 4;
    uint32_t sw_ver : 8;
    sub_io_info_t sub_io[SUB_IO_NUM];
} node_reg_info_t;

typedef struct sub_info
{
    uint8_t io_type;
    uint8_t io_num;
    uint8_t chan_mode;
    uint8_t reg_type;
    uint8_t reg_len;
    uint8_t data_len;
    uint32_t start_addr;
    uint32_t start_addr2;
    uint32_t end_addr;
    uint32_t chan_data[MAX_DATA_NUM];
    uint32_t order_data[MAX_DATA_NUM];
    float set_data[MAX_DATA_NUM];

    int eip_in_start;
    int eip_in_end;
    int eip_out_start;
    int eip_out_end;

    int iec104_baseaddr;
    int iec104_addr[MAX_DATA_NUM];

    int scale;
    float rtd_cur;

    union
    {
        // uint32_t count[MAX_DATA_NUM];
        // int pw_status[MAX_DATA_NUM];
        // ssi_cfg_t ssi[AIN_CHAN_MAX];
        hsc_pwm_cfg_t hsc_pwm;
        tc_cfg_t tc_cfg[AIN_CHAN_MAX];
        aio_cfg_pack_t aio;
    } cfg;

    int32_t filter_data[AIN_CHAN_MAX][FILT_NUM];
    uint32_t filter_count[AIN_CHAN_MAX];
    uint32_t filter_start;
} sub_info_t;

typedef struct mode_info
{
    uint8_t io_type;
    uint8_t io_num;
    uint8_t chan_mode;
    uint8_t hw_ver;

    uint8_t is_reg;
    uint8_t is_start;
    uint8_t sub_num;
    sub_info_t sub_io[SUB_IO_NUM];

    uint8_t in_len;
    uint8_t out_len;
    // uint8_t in_data[MSG_MAX_LEN];
    // uint8_t out_data[MSG_MAX_LEN];

    int slave_id;
    int slot_id;
    int delay;
    int err_count;

    uint8_t cfg_set;

    uint8_t io_ver;
    uint8_t io_status;
    uint8_t upgrading;
    uint8_t reload_flag;
    char io_name[32];
    uint8_t cfg_need;
    uint8_t is_last;

    char written[MAX_DATA_NUM];

    // char test_flag[MAX_DATA_NUM];
    struct timeval start_time;
    int test_time;
    int take_time;
    // float calib_x[AIN_CHAN_MAX][CALIB_MAX];
    char use_default;


    int cmd_cfg;
    int read_cfg;
} mode_info_t;

typedef struct load_info
{
    int cmd;
    int slot;
    char file_name[128];
    void *data;
} load_info_t;

#endif
